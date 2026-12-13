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

import (
	"context"
	"testing"

	"ragflow/internal/dao"
	"ragflow/internal/entity"
	"ragflow/internal/permission"
	"ragflow/internal/phase1"
)

func grantReaderOnFinance(t *testing.T) {
	t.Helper()
	grants := []ACLGrant{{"user", userAlice}}
	if _, _, err := NewACLService().UpdateDatasetACL(finAdmin, "ds-fin", UpdateACLRequest{Grants: &grants}); err != nil {
		t.Fatal(err)
	}
}

// The gate every dataset search goes through (SearchDatasets, retrieval,
// MCP) requires "use": a granted reader passes, an ungranted employee does not.
func TestSearchGateAdmitsGrantedReaders(t *testing.T) {
	setupACL(t)
	grantReaderOnFinance(t)
	checker := permission.NewDatabaseChecker(dao.DB)
	kbs, err := LoadAuthorizedKBs(reader, dao.DB, checker, dao.NewKnowledgebaseDAO(), []string{"ds-fin"}, permission.OperationUse)
	if err != nil || len(kbs) != 1 {
		t.Fatalf("granted reader: kbs=%d err=%v", len(kbs), err)
	}
	stranger := employeeCtx("bob", permission.Principals{EmployeeID: userBob, Tags: []string{"u:" + userBob}})
	if _, err := LoadAuthorizedKBs(stranger, dao.DB, checker, dao.NewKnowledgebaseDAO(), []string{"ds-fin"}, permission.OperationUse); err == nil {
		t.Fatal("an ungranted employee must not search ds-fin")
	}
}

func TestWholeDatasetViewsNeedManagers(t *testing.T) {
	setupACL(t)
	grantReaderOnFinance(t)
	if err := RequireWholeDatasetAccess(reader, "ds-fin"); err == nil {
		t.Fatal("a reader must not see whole-dataset views")
	}
	if err := RequireWholeDatasetAccess(finAdmin, "ds-fin"); err != nil {
		t.Fatalf("the manager: %v", err)
	}
	if err := RequireWholeDatasetAccess(permission.WithIdentity(context.Background(), "ops", aclTenant), "ds-fin"); err != nil {
		t.Fatalf("ohmyrag's own users are not restricted here: %v", err)
	}
}

func TestReadableDocumentsAndRecheck(t *testing.T) {
	db := setupACL(t)
	valid := string(entity.StatusValid)
	if err := db.Create(&entity.Document{ID: "doc-2", KbID: "ds-fin", CreatedBy: "ops", Status: &valid,
		ParserConfig: entity.JSONMap{}, ACLMode: entity.ACLModeOverride}).Error; err != nil {
		t.Fatal(err)
	}
	grantReaderOnFinance(t) // doc-1 inherits the grant; doc-2 overrides with none

	readable, restricted, err := employeeReadableDocuments(reader, []string{"ds-fin"})
	if err != nil || !restricted || !readable["doc-1"] || readable["doc-2"] {
		t.Fatalf("readable=%v restricted=%v err=%v", readable, restricted, err)
	}
	if _, restricted, _ := employeeReadableDocuments(permission.WithIdentity(context.Background(), "ops", aclTenant), []string{"ds-fin"}); restricted {
		t.Fatal("ohmyrag's own users are not restricted")
	}

	chunks := []map[string]interface{}{{"doc_id": "doc-1", "id": "c1"}, {"doc_id": "doc-2", "id": "c2"},
		{"doc_id": "ds-fin", "id": "compiled"}, {"id": "no-doc"}}
	aggs := []map[string]interface{}{{"doc_id": "doc-1"}, {"doc_id": "doc-2"}}
	kept, keptAggs, err := RecheckReadableHits(reader, []string{"ds-fin"}, chunks, aggs)
	if err != nil || len(kept) != 1 || kept[0]["id"] != "c1" || len(keptAggs) != 1 {
		t.Fatalf("kept %v aggs %v err %v", kept, keptAggs, err)
	}
}

// countingDirectory records resolve batch sizes.
type countingDirectory struct {
	aclDirectory
	batches []int
}

func (d *countingDirectory) ResolvePrincipals(ctx context.Context, refs []phase1.PrincipalRef) ([]phase1.Principal, error) {
	d.batches = append(d.batches, len(refs))
	return d.aclDirectory.ResolvePrincipals(ctx, refs)
}

func TestNameLookupsStayWithinPhase1Limit(t *testing.T) {
	setupACL(t)
	counting := &countingDirectory{}
	employeeDirectory = func() (employeeIntrospector, string) { return counting, aclTenant }
	refs := make([]phase1.PrincipalRef, 1001)
	for i := range refs {
		refs[i] = phase1.PrincipalRef{Type: "user", ID: userAlice}
	}
	if _, err := resolveInBatches(context.Background(), refs); err != nil {
		t.Fatal(err)
	}
	if len(counting.batches) != 3 || counting.batches[0] != 500 || counting.batches[2] != 1 {
		t.Fatalf("batches %v", counting.batches)
	}
}
