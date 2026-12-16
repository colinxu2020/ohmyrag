package handler

import (
	"context"
	"encoding/json"

	"ragflow/internal/dao"
	"ragflow/internal/entity"
	"ragflow/internal/observability"
	"ragflow/internal/permission"
	"ragflow/internal/service"
	"ragflow/internal/service/chunk"
	"ragflow/internal/service/dataset"
)

// employeeKB is the native, read-only MCP surface. The employee and destination
// come from the verified request and server configuration, never tool arguments.
type employeeKB struct {
	datasets *dataset.DatasetService
	chunks   *chunk.ChunkService
}

type employeePassage struct {
	DocumentID string `json:"document_id"`
	ChunkID    string `json:"chunk_id"`
	Title      string `json:"title"`
	Content    string `json:"content"`
}

func employeeToolContext(ctx context.Context) (context.Context, error) {
	if _, ok := permission.PrincipalsFromContext(ctx); !ok {
		return nil, permission.ErrUnauthenticated
	}
	return withEmployeeModelProvider(ctx)
}

func (kb *employeeKB) Search(ctx context.Context, query string, limit int) (text string, err error) {
	ctx, err = employeeToolContext(ctx)
	if err != nil {
		return "", err
	}
	ctx, timer := observability.StartRetrieval(ctx)
	defer func() { timer.Finish(ctx, "employee_mcp", err == nil) }()
	timer.Enter(observability.Permissions)
	ids, err := permission.ModelDatasetIDs(ctx, dao.DB)
	if err != nil {
		return "", err
	}
	if len(ids) == 0 {
		if err := service.RecordEmployeeRetrieval(ctx, entity.RetrievalPurposeModel, nil, query, nil); err != nil {
			return "", err
		}
		return `{"passages":[]}`, nil
	}
	off := false
	result, err := kb.datasets.SearchDatasets(ctx, &service.SearchDatasetsRequest{
		DatasetIDs: ids, Question: query, PageSize: &limit, IncludeCompiledChunks: &off, UseKG: &off,
	})
	if err != nil {
		return "", err
	}
	timer.Enter(observability.Postprocess)
	return renderEmployeePassages(result.Chunks)
}

// No raw search response, storage locations, thumbnails or arbitrary metadata.
func renderEmployeePassages(chunks []map[string]any) (string, error) {
	passages := make([]employeePassage, 0, len(chunks))
	for _, row := range chunks {
		doc, _ := row["document_id"].(string)
		id, _ := row["id"].(string)
		body, _ := row["content"].(string)
		title, _ := row["document_keyword"].(string)
		if doc == "" || id == "" || body == "" {
			continue
		}
		passages = append(passages, employeePassage{doc, id, title, body})
	}
	out, err := json.Marshal(map[string]any{"passages": passages})
	return string(out), err
}

func (kb *employeeKB) OpenCitation(ctx context.Context, docID, chunkID string) (string, error) {
	ctx, err := employeeToolContext(ctx)
	if err != nil {
		return "", err
	}
	doc, err := dao.NewDocumentDAO().GetByID(ctx, dao.DB, docID)
	if err != nil {
		return "", err
	}
	// ChunkService checks both resources and the chunk's owning document.
	passage, err := kb.chunks.Get(ctx, &service.GetChunkRequest{DatasetID: doc.KbID, DocumentID: doc.ID, ChunkID: chunkID})
	if err != nil {
		return "", err
	}
	if err = service.RecheckEmployee(ctx); err != nil {
		return "", err
	}
	ids, err := permission.ListReadableDocumentIDs(ctx, dao.DB, []string{doc.KbID}, []string{doc.ID})
	if err != nil || len(ids) != 1 {
		return "", permission.ErrPermissionDenied
	}
	text, _ := passage.Chunk["content_with_weight"].(string)
	if text == "" {
		text, _ = passage.Chunk["content"].(string)
	}
	if text == "" {
		return "", permission.ErrResourceNotFound
	}
	rows := []map[string]any{{"document_id": doc.ID}}
	if err = service.RecordEmployeeRetrieval(ctx, entity.RetrievalPurposeModel, []string{doc.KbID}, "", rows); err != nil {
		return "", err
	}
	var title string
	if doc.Name != nil {
		title = *doc.Name
	}
	out, err := json.Marshal(employeePassage{doc.ID, chunkID, title, text})
	return string(out), err
}
