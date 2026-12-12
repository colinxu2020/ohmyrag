//
//  Copyright 2026 The InfiniFlow Authors. All Rights Reserved.
//
//  Licensed under the Apache License, Version 2.0 (the "License");
//  you may not use this file except in compliance with the License.
//  You may obtain a copy of the License at
//
//      http://www.apache.org/licenses/LICENSE-2.0
//
//  Unless required by applicable law or agreed to in writing, software
//  distributed under the License is distributed on an "AS IS" BASIS,
//  WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
//  See the License for the specific language governing permissions and
//  limitations under the License.
//

package document

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"path/filepath"
	"ragflow/internal/license"
	"strings"

	"ragflow/internal/common"
	"ragflow/internal/dao"
	enginetypes "ragflow/internal/engine/types"
	"ragflow/internal/entity"
	"ragflow/internal/parser/parser"
	"ragflow/internal/parser/tableutil"
	"ragflow/internal/permission"
	permissionresponse "ragflow/internal/permission/response"
	"ragflow/internal/service"
	"ragflow/internal/storage"
	"ragflow/internal/utility"
)

var ErrDocumentImageNotFound = errors.New("document image not found")

// GetDocumentImage serves legacy KB-scoped image IDs only when an indexed
// chunk proves which accessible document owns the exact image ID.
func (s *DocumentService) GetDocumentImage(ctx context.Context, imageID string) ([]byte, error) {
	bucket, _, ok := strings.Cut(imageID, "-")
	if !ok || len(bucket) != 32 {
		return nil, ErrDocumentImageNotFound
	}
	if decoded, err := hex.DecodeString(bucket); err != nil || len(decoded) != 16 {
		return nil, ErrDocumentImageNotFound
	}
	docID, err := s.imageDocumentID(ctx, bucket, imageID, "")
	if err != nil {
		if !errors.Is(err, ErrDocumentImageNotFound) {
			common.Error("Failed to find document image", err)
			return nil, errors.New("Failed to find document image")
		}
		return nil, err
	}
	if docID == "" {
		return nil, ErrDocumentImageNotFound
	}
	return s.GetDocumentImageForDocument(ctx, docID, imageID)
}

// GetDocumentImageForDocument retrieves an image after proving that the exact
// composite image ID belongs to an indexed chunk of an accessible document.
func (s *DocumentService) GetDocumentImageForDocument(ctx context.Context, docID, imageID string) ([]byte, error) {
	doc, err := s.documentDAO.GetByID(ctx, dao.DB, docID)
	if err != nil && !dao.IsNotFoundErr(err) {
		return nil, fmt.Errorf("load image document: %w", err)
	}
	if err != nil || doc == nil {
		return nil, ErrDocumentImageNotFound
	}
	if err := service.CheckDocumentAccess(ctx, doc.ID, doc.KbID, permission.OperationRead); err != nil {
		if !permissionresponse.IsPermissionError(err) {
			return nil, err
		}
		return nil, ErrDocumentImageNotFound
	}
	bucket, objectKey, ok := strings.Cut(imageID, "-")
	if !ok || bucket == "" || objectKey == "" {
		return nil, ErrDocumentImageNotFound
	}
	ownerID, err := s.imageDocumentID(ctx, doc.KbID, imageID, doc.ID)
	if err != nil {
		return nil, err
	}
	if ownerID != doc.ID {
		return nil, ErrDocumentImageNotFound
	}

	storageImpl := storage.GetStorageFactory().GetStorage()
	if storageImpl == nil {
		return nil, fmt.Errorf("storage not initialized")
	}

	data, err := storageImpl.Get(ctx, bucket, objectKey)
	if err != nil {
		return nil, fmt.Errorf("load document image: %w", err)
	}
	if len(data) == 0 {
		return nil, ErrDocumentImageNotFound
	}
	data, _, err = convertTIFFToPNG(data)
	if err != nil {
		return nil, fmt.Errorf("convert document image for preview: %w", err)
	}
	return data, nil
}

// GetDocumentThumbnail resolves the storage key exclusively from authorized
// document metadata.
func (s *DocumentService) GetDocumentThumbnail(ctx context.Context, docID string) ([]byte, error) {
	doc, err := s.documentDAO.GetByID(ctx, dao.DB, docID)
	if err != nil && !dao.IsNotFoundErr(err) {
		return nil, fmt.Errorf("load thumbnail document: %w", err)
	}
	if err != nil || doc == nil {
		return nil, ErrDocumentImageNotFound
	}
	if err := service.CheckDocumentAccess(ctx, doc.ID, doc.KbID, permission.OperationRead); err != nil {
		if !permissionresponse.IsPermissionError(err) {
			return nil, err
		}
		return nil, ErrDocumentImageNotFound
	}
	if doc.Thumbnail == nil || *doc.Thumbnail == "" || strings.HasPrefix(*doc.Thumbnail, imgBase64Prefix) {
		return nil, ErrDocumentImageNotFound
	}
	storageImpl := storage.GetStorageFactory().GetStorage()
	if storageImpl == nil {
		return nil, fmt.Errorf("storage not initialized")
	}
	data, err := storageImpl.Get(ctx, doc.KbID, *doc.Thumbnail)
	if err != nil {
		return nil, fmt.Errorf("load document thumbnail: %w", err)
	}
	if len(data) == 0 {
		return nil, ErrDocumentImageNotFound
	}
	data, _, err = convertTIFFToPNG(data)
	if err != nil {
		return nil, fmt.Errorf("convert document thumbnail for preview: %w", err)
	}
	return data, nil
}

func (s *DocumentService) imageDocumentID(ctx context.Context, kbID, imageID, docID string) (string, error) {
	if s.docEngine == nil {
		return "", ErrDocumentImageNotFound
	}
	tenantID, err := dao.GetTenantIDByKBID(ctx, dao.DB, kbID)
	if err != nil {
		if !dao.IsNotFoundErr(err) {
			return "", fmt.Errorf("load image dataset tenant: %w", err)
		}
		return "", ErrDocumentImageNotFound
	}
	filter := map[string]any{"img_id": imageID}
	if docID != "" {
		filter["doc_id"] = docID
	}
	result, err := s.docEngine.Search(ctx, &enginetypes.SearchRequest{
		IndexNames:   []string{service.IndexName(tenantID)},
		KbIDs:        []string{kbID},
		Limit:        1,
		SelectFields: []string{"doc_id", "img_id"},
		Filter:       filter,
	})
	if err != nil {
		return "", fmt.Errorf("find document image: %w", err)
	}
	if result == nil {
		return "", ErrDocumentImageNotFound
	}
	for _, chunk := range result.Chunks {
		foundDocID, _ := chunk["doc_id"].(string)
		foundImageID, _ := chunk["img_id"].(string)
		if foundDocID != "" && foundImageID == imageID && (docID == "" || foundDocID == docID) {
			return foundDocID, nil
		}
	}
	return "", ErrDocumentImageNotFound
}

func (s *DocumentService) GetDocumentPreview(ctx context.Context, docID string) (*DocumentPreview, error) {
	doc, err := s.documentDAO.GetByID(ctx, dao.DB, docID)
	if err != nil || doc == nil {
		return nil, ErrPreviewDocumentNotFound
	}

	// Keep access denial indistinguishable from a missing document so callers
	// cannot probe document IDs.
	if service.CheckDocumentAccess(ctx, doc.ID, doc.KbID, permission.OperationRead) != nil {
		return nil, ErrPreviewDocumentNotFound
	}

	fileName := ""
	if doc.Name != nil {
		fileName = *doc.Name
	}

	// Preview artifacts generated during ingestion are served as-is. A handled
	// type must not fall back to its raw source when the generated
	// representation is unavailable.
	if previewData, previewType, handled, perr := preparePreviewPresentation(ctx, doc, fileName); handled {
		if perr != nil {
			return nil, perr
		}
		return &DocumentPreview{
			Data:        previewData,
			ContentType: previewType,
			FileName:    previewFileName(fileName),
		}, nil
	}

	bucket, name, err := s.GetDocumentStorageAddress(ctx, doc)
	if err != nil {
		return nil, fmt.Errorf("resolve storage address for document %s: %w", docID, err)
	}

	storageImpl := storage.GetStorageFactory().GetStorage()
	if storageImpl == nil {
		return nil, fmt.Errorf("storage not initialized")
	}

	data, err := storageImpl.Get(ctx, bucket, name)
	if err != nil {
		return nil, fmt.Errorf("read document object %s/%s: %w", bucket, name, err)
	}
	if len(data) == 0 {
		return nil, ErrPreviewFileEmpty
	}

	ext := utility.GetFileExtension(fileName)
	contentType := utility.GetContentType(ext, doc.Type)

	// Legacy .doc (OLE2) documents cannot be rendered by the
	// .docx-only web previewer; serve extracted plain text instead.
	if ext == "doc" {
		if text, cerr := extractDOCPreviewText(ctx, fileName, data); cerr == nil {
			data = []byte(text)
			contentType = "text/plain; charset=utf-8"
		} else if errors.Is(cerr, license.ErrFeatureDisabled) {
			return nil, cerr
		}
	}

	data, converted, err := convertTIFFToPNG(data)
	if err != nil {
		return nil, fmt.Errorf("convert document preview image: %w", err)
	}
	if converted {
		contentType = "image/png"
		fileName = previewFileNameWithExtension(fileName, ".png")
	}

	return &DocumentPreview{
		Data:        data,
		ContentType: contentType,
		FileName:    fileName,
	}, nil
}

// extractDOCPreviewText extracts plain text from a legacy .doc
// document via the office_oxide-backed DOCParser. The parser only emits JSON
// payloads, so the preview text is flattened from the JSON items.
func extractDOCPreviewText(ctx context.Context, filename string, data []byte) (string, error) {
	p, actual, err := parser.GetTextOnlyParser(utility.FileTypeDOC, data)
	if err != nil {
		return "", err
	}
	if actual != utility.FileTypeDOC {
		common.Warn(fmt.Sprintf("file %q: requested format doc; detected %s; continuing with the %s parser", filename, actual, actual))
	}
	res := p.ParseWithResult(ctx, filename, data)
	if res.Err != nil {
		return "", res.Err
	}
	return docPreviewText(res)
}

// docPreviewText flattens parser items for the legacy .doc preview. Table
// items carry only TableData, so render them instead of dropping the table
// content from the preview.
func docPreviewText(res parser.ParseResult) (string, error) {
	if len(res.JSON) == 0 {
		return "", fmt.Errorf("doc preview: no content extracted")
	}
	parts := make([]string, 0, len(res.JSON))
	for _, item := range res.JSON {
		m := item.ToMap()
		if text, ok := m["text"].(string); ok && text != "" {
			parts = append(parts, text)
			continue
		}
		if table, ok := m["table"].(*entity.TableData); ok && table != nil {
			parts = append(parts, tableutil.RenderTableHTML(table))
		}
	}
	return strings.Join(parts, "\n"), nil
}

// preparePreviewPresentation lets the enterprise edition serve a generated
// preview artifact for its own file types. The community stub returns
// handled=false and the original bytes are served unchanged.
func preparePreviewPresentation(ctx context.Context, doc *entity.Document, fileName string) ([]byte, string, bool, error) {
	return preparePreviewPresentationEE(ctx, doc, fileName)
}

// cleanupPreviewArtifacts lets the enterprise edition remove generated preview
// artifacts together with the document that owns them.
func cleanupPreviewArtifacts(ctx context.Context, doc *entity.Document) {
	cleanupPreviewArtifactsEE(ctx, doc)
}

// previewFileName keeps the source stem and matches the generated PDF payload.
func previewFileName(fileName string) string {
	return previewFileNameWithExtension(fileName, ".pdf")
}

func previewFileNameWithExtension(fileName, extension string) string {
	if strings.TrimSpace(fileName) == "" {
		return "preview" + extension
	}
	ext := filepath.Ext(fileName)
	if ext == "" {
		return fileName + extension
	}
	return strings.TrimSuffix(fileName, ext) + extension
}
