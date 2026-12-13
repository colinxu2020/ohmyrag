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
	"net/url"
	"testing"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"

	"ragflow/internal/dao"
	"ragflow/internal/entity"
	"ragflow/internal/permission"
	"ragflow/internal/testutil"
)

// A grant revoked while a search runs must not let its hits through.
func TestRecheckDropsHitsNoLongerReadable(t *testing.T) {
	db, err := gorm.Open(sqlite.Open("file:"+url.QueryEscape(t.Name())+"?mode=memory&cache=shared"),
		&gorm.Config{Logger: testutil.NewDBLogger()})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&entity.Knowledgebase{}, &entity.Document{}, &entity.UserTenant{}, &entity.ResourceGrant{}); err != nil {
		t.Fatal(err)
	}
	valid := string(entity.StatusValid)
	owner := "dept-a"
	seed := []any{
		&entity.Knowledgebase{ID: "ds", UserID: "u0", CreatedBy: "u0", TenantID: "company", Name: "ds", EmbdID: "e",
			Permission: string(entity.TenantPermissionTeam), Status: &valid, OwnerDepartmentID: &owner},
		&entity.Document{ID: "keep", KbID: "ds", CreatedBy: "u0", Status: &valid, ParserConfig: entity.JSONMap{}, ACLMode: entity.ACLModeOverride},
		&entity.Document{ID: "revoked", KbID: "ds", CreatedBy: "u0", Status: &valid, ParserConfig: entity.JSONMap{}, ACLMode: entity.ACLModeOverride},
		&entity.ResourceGrant{ID: "g", ResourceKind: entity.GrantResourceDocument, ResourceID: "keep", PrincipalTag: "u:alice"},
		&entity.UserTenant{ID: "m", UserID: "alice", TenantID: "company", Role: "normal", Status: &valid},
	}
	for _, row := range seed {
		if err := db.Create(row).Error; err != nil {
			t.Fatal(err)
		}
	}
	orig := dao.DB
	dao.DB = db
	t.Cleanup(func() { dao.DB = orig })

	ctx := permission.WithPrincipals(permission.WithIdentity(context.Background(), "alice", "company"),
		permission.Principals{EmployeeID: "alice", Tags: []string{"u:alice"}})
	chunks := []map[string]interface{}{{"doc_id": "keep", "id": "c1"}, {"doc_id": "revoked", "id": "c2"}, {"id": "no-doc"}}
	aggs := []map[string]interface{}{{"doc_id": "keep", "count": 1}, {"doc_id": "revoked", "count": 1}}

	keptChunks, keptAggs, err := recheckReadableHits(ctx, []string{"ds"}, chunks, aggs)
	if err != nil {
		t.Fatal(err)
	}
	if len(keptChunks) != 1 || keptChunks[0]["id"] != "c1" || len(keptAggs) != 1 || keptAggs[0]["doc_id"] != "keep" {
		t.Fatalf("kept chunks %v, aggs %v", keptChunks, keptAggs)
	}
}
