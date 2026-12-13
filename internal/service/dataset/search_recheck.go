//
//  Copyright 2026 The ohmyrag Authors. All Rights Reserved.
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

package dataset

import (
	"context"

	"ragflow/internal/dao"
	"ragflow/internal/permission"
)

// recheckReadableHits drops hits whose document the caller can no longer read.
// The readable list that scoped the search was computed before it ran, and a
// grant may be revoked (or a document retired) meanwhile; the returned hits are
// checked again against the current grants in a fresh query.
func recheckReadableHits(ctx context.Context, datasetIDs []string, chunks, docAggs []map[string]interface{}) ([]map[string]interface{}, []map[string]interface{}, error) {
	hitIDs := make([]string, 0, len(chunks))
	for _, chunk := range chunks {
		if id, ok := chunk["doc_id"].(string); ok && id != "" {
			hitIDs = append(hitIDs, id)
		}
	}
	readable := map[string]bool{}
	if len(hitIDs) > 0 {
		ids, err := permission.ListReadableDocumentIDs(ctx, dao.DB, datasetIDs, hitIDs)
		if err != nil {
			return nil, nil, err
		}
		for _, id := range ids {
			readable[id] = true
		}
	}
	keptChunks := make([]map[string]interface{}, 0, len(chunks))
	for _, chunk := range chunks {
		if id, _ := chunk["doc_id"].(string); readable[id] {
			keptChunks = append(keptChunks, chunk)
		}
	}
	keptAggs := make([]map[string]interface{}, 0, len(docAggs))
	for _, agg := range docAggs {
		if id, _ := agg["doc_id"].(string); readable[id] {
			keptAggs = append(keptAggs, agg)
		}
	}
	return keptChunks, keptAggs, nil
}
