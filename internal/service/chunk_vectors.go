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

package service

import (
	"context"
	"errors"
	"slices"

	"ragflow/internal/common"
	"ragflow/internal/dao"
	"ragflow/internal/engine"
	"ragflow/internal/service/nlp"
)

func HydrateChunkVectors(ctx context.Context, kbinfos map[string]interface{}, tenantIDs []string, kbIDs []string, dim int, docEngine engine.DocEngine) (int, error) {
	chunks, _ := kbinfos["chunks"].([]map[string]interface{})
	if len(chunks) == 0 || len(tenantIDs) == 0 {
		return 0, nil
	}
	if docEngine == nil {
		docEngine = engine.Get()
	}
	if docEngine == nil {
		return 0, nil
	}

	// A vector counts as present only when it carries signal. The agentic
	// evidence pool reaches this function with no `vector` key at all (the
	// runtime chunk shape has no vector field), and the naive path ships zero
	// placeholders for chunks whose embedding was not selected. Python refills
	// both, because _hydrate_chunk_vectors treats a chunk as already hydrated
	// only when `any(x for x in v)` (dialog_service.py:93-95). A length check
	// alone skips exactly the chunks hydration exists for, leaving them at zero
	// similarity where they can never be cited.
	svc := nlp.NewRetrievalService(docEngine, dao.NewDocumentDAO())
	if engine.Type(docEngine) != engine.EngineOpenGauss {
		if dim <= 0 {
			dim = firstChunkVectorDim(chunks)
		}
		if dim <= 0 {
			return 0, nil
		}
		return hydrateVectorBatch(ctx, svc, chunks, tenantIDs, kbIDs, dim)
	}
	batches := make(map[string][]map[string]any)
	for _, chunk := range chunks {
		kb := common.FirstEngineString(chunk["kb_id"])
		if kb == "" {
			kb = common.FirstEngineString(chunk["dataset_id"])
		}
		if kb == "" && len(kbIDs) == 1 {
			kb = kbIDs[0]
		}
		if kb == "" || (len(kbIDs) > 0 && !slices.Contains(kbIDs, kb)) {
			continue
		}
		batches[kb] = append(batches[kb], chunk)
	}
	hits := 0
	var batchErr error
	for kb, batch := range batches {
		batchDim := dim
		if storedDim := storedChunkVectorDim(batch); storedDim > 0 {
			batchDim = storedDim
		}
		if batchDim <= 0 {
			continue
		}
		n, err := hydrateVectorBatch(ctx, svc, batch, tenantIDs, []string{kb}, batchDim)
		if err != nil {
			batchErr = errors.Join(batchErr, err)
		}
		hits += n
	}
	return hits, batchErr
}

func hydrateVectorBatch(ctx context.Context, svc *nlp.RetrievalService, chunks []map[string]any, tenantIDs, kbIDs []string, dim int) (int, error) {
	var ids []string
	for _, chunk := range chunks {
		if id, _ := chunk["chunk_id"].(string); id != "" && !vectorHasSignal(chunkVector(chunk)) {
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		return 0, nil
	}
	vectors, err := svc.FetchChunkVectors(ctx, ids, tenantIDs, kbIDs, dim)
	if err != nil {
		return 0, err
	}
	hits := 0
	for _, chunk := range chunks {
		id, _ := chunk["chunk_id"].(string)
		if vec := vectors[id]; vectorHasSignal(vec) && !vectorHasSignal(chunkVector(chunk)) {
			chunk["vector"] = vec
			hits++
		}
	}
	return hits, nil
}

// chunkVector reads a chunk's embedding vector in the shapes the in-process
// layers produce ([]float64; []interface{} after a JSON round-trip).
func chunkVector(cm map[string]interface{}) []float64 {
	switch v := cm["vector"].(type) {
	case []float64:
		return v
	case []interface{}:
		out := make([]float64, 0, len(v))
		for _, item := range v {
			f, ok := item.(float64)
			if !ok {
				return nil
			}
			out = append(out, f)
		}
		return out
	}
	return nil
}

// vectorHasSignal reports whether a vector has any non-zero component, mirroring
// Python's `any(x for x in v)` (dialog_service.py:94). A placeholder of zeros is
// the shape both retrieval paths leave behind for a chunk whose embedding was
// not selected, and it must be refilled rather than treated as hydrated.
func vectorHasSignal(v []float64) bool {
	for _, x := range v {
		if x != 0 {
			return true
		}
	}
	return false
}

// firstChunkVectorDim returns the dimension carried by the first chunk vector,
// which is the dimension naming the q_{dim}_vec field. Zero means no chunk
// carries a vector at all.
func firstChunkVectorDim(chunksRaw []map[string]interface{}) int {
	for _, cm := range chunksRaw {
		if v := chunkVector(cm); len(v) > 0 {
			return len(v)
		}
	}
	return 0
}

func storedChunkVectorDim(chunks []map[string]any) int {
	for _, chunk := range chunks {
		if vec := chunkVector(chunk); vectorHasSignal(vec) {
			return len(vec)
		}
	}
	return 0
}
