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

package service

// Helpers that keep company employees inside their document grants on paths
// that work on whole datasets. ohmyrag's own users are never restricted here.

import (
	"context"

	"ragflow/internal/dao"
	"ragflow/internal/permission"
)

// RecheckReadableHits drops hits whose document the employee can no longer
// read. The readable list that scoped a search was computed before it ran, and
// a grant may be revoked (or a document retired) meanwhile, so the hits are
// checked again against the current grants in a fresh query. Hits without a
// document of their own (e.g. dataset-level compiled chunks, whose doc_id is
// the dataset) are dropped too: they aggregate documents the employee may not
// read. Callers apply it to employee requests only.
func RecheckReadableHits(ctx context.Context, datasetIDs []string, chunks, docAggs []map[string]interface{}) ([]map[string]interface{}, []map[string]interface{}, error) {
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

// employeeReadableDocuments returns the documents of datasetIDs the employee
// may read now, and false (no restriction) for other callers.
func employeeReadableDocuments(ctx context.Context, datasetIDs []string) (map[string]bool, bool, error) {
	if _, employee := permission.PrincipalsFromContext(ctx); !employee {
		return nil, false, nil
	}
	ids, err := permission.ListReadableDocumentIDs(ctx, dao.DB, datasetIDs, nil)
	if err != nil {
		return nil, true, err
	}
	readable := make(map[string]bool, len(ids))
	for _, id := range ids {
		readable[id] = true
	}
	return readable, true, nil
}

// RequireWholeDatasetAccess guards views built from every document of a
// dataset (navigation, knowledge graph): an employee needs to manage the
// dataset, because a reader may be granted only some of its documents.
func RequireWholeDatasetAccess(ctx context.Context, datasetID string) error {
	if _, employee := permission.PrincipalsFromContext(ctx); !employee {
		return nil
	}
	return permission.NewDatabaseChecker(dao.DB).CheckResource(ctx,
		permission.ResourceRef{Kind: permission.ResourceKindDataset, ID: datasetID}, permission.OperationUpdate)
}

// employeeDatasetRole lets company employees change datasets only when they
// are super admins or administer at least one department; which datasets they
// may change is then decided per dataset by the document-grant policy.
func employeeDatasetRole(ctx context.Context, action permission.Action) error {
	principals, employee := permission.PrincipalsFromContext(ctx)
	if !employee || action == permission.ActionRead {
		return nil
	}
	if principals.SuperAdmin || len(principals.ManagedDepartmentIDs) > 0 {
		return nil
	}
	return permission.ErrPermissionDenied
}
