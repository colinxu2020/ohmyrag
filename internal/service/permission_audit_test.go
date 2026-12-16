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
	"time"

	"ragflow/internal/common"
	"ragflow/internal/dao"
	"ragflow/internal/entity"
	"ragflow/internal/observability"
	"ragflow/internal/permission"
)

func TestEmployeeSearchesAreAudited(t *testing.T) {
	db := setupACL(t)
	chunks := []map[string]interface{}{{"document_id": "doc-b"}, {"doc_id": "doc-a"}, {"document_id": "doc-b"}, {"id": "no-doc"}}
	ctx, timer := observability.StartRetrieval(reader)
	if err := RecordEmployeeRetrieval(ctx, entity.RetrievalPurposeDisplay, []string{"ds-2", "ds-1", "ds-1"}, "报销标准是多少", chunks); err != nil {
		t.Fatal(err)
	}
	profile := timer.Finish(ctx, "test", true)
	if last := profile.Stages[len(profile.Stages)-1]; last.Name != observability.Audit {
		t.Fatalf("expected audit timing, got %+v", profile)
	}
	if err := RecordEmployeeRetrieval(permission.WithModelProvider(reader, "deepseek"), entity.RetrievalPurposeDisplay, []string{"ds-1"}, "给模型的问题", nil); err != nil {
		t.Fatal(err)
	}
	native := permission.WithIdentity(context.Background(), "ops", aclTenant)
	if err := RecordEmployeeRetrieval(native, entity.RetrievalPurposeDisplay, []string{"ds-1"}, "ops search", chunks); err != nil {
		t.Fatal(err)
	}

	var rows []entity.RetrievalAudit
	db.Order("purpose").Find(&rows)
	if len(rows) != 2 {
		t.Fatalf("rows %d, want 2 (ohmyrag's own users are not recorded)", len(rows))
	}
	display, model := rows[0], rows[1]
	if display.Purpose != entity.RetrievalPurposeDisplay || display.EmployeeID != userAlice || display.Query != "报销标准是多少" ||
		display.DatasetIDs != "ds-1,ds-2" || display.DocumentIDs != "doc-a,doc-b" || display.HitCount != 4 || display.TenantID != aclTenant {
		t.Fatalf("display row %+v", display)
	}
	if model.Purpose != entity.RetrievalPurposeModel || model.Provider != "deepseek" {
		t.Fatalf("model row %+v", model)
	}
}

func TestGrantChangesAreAuditedInTheSameTransaction(t *testing.T) {
	db := setupACL(t)
	acl := NewACLService()
	grants := []ACLGrant{{"user", userAlice}}
	providers := []string{"deepseek", "openai"}
	if _, _, err := acl.UpdateDatasetACL(finAdmin, "ds-fin", UpdateACLRequest{Grants: &grants, AllowedProviders: &providers}); err != nil {
		t.Fatal(err)
	}
	// Saving the same values again changes nothing and records nothing.
	if _, _, err := acl.UpdateDatasetACL(finAdmin, "ds-fin", UpdateACLRequest{Grants: &grants}); err != nil {
		t.Fatal(err)
	}
	override := entity.ACLModeOverride
	if _, _, err := acl.UpdateDocumentACL(finAdmin, "doc-1", UpdateACLRequest{ACLMode: &override}); err != nil {
		t.Fatal(err)
	}

	var rows []entity.GrantAudit
	db.Order("resource_kind").Find(&rows)
	if len(rows) != 2 {
		t.Fatalf("grant audit rows %d, want 2", len(rows))
	}
	dataset, document := rows[0], rows[1]
	if dataset.ResourceID != "ds-fin" || dataset.EmployeeID != "fa" ||
		dataset.Before["allowed_providers"] != "deepseek" || dataset.After["allowed_providers"] != "deepseek,openai" ||
		dataset.Before["grants"] != "" || dataset.After["grants"] != "u:"+userAlice {
		t.Fatalf("dataset change %+v", dataset)
	}
	if _, changed := dataset.After["owner_department_id"]; changed {
		t.Fatalf("unchanged fields must not be recorded: %+v", dataset.After)
	}
	if document.ResourceID != "doc-1" || document.Before["acl_mode"] != "inherit" || document.After["acl_mode"] != "override" {
		t.Fatalf("document change %+v", document)
	}

	// A rejected change leaves no audit row behind.
	outside := []ACLGrant{{"group", salesTeam}}
	if _, code, _ := acl.UpdateDatasetACL(finAdmin, "ds-fin", UpdateACLRequest{Grants: &outside}); code != common.CodeForbidden {
		t.Fatalf("code %v", code)
	}
	var count int64
	db.Model(&entity.GrantAudit{}).Count(&count)
	if count != 2 {
		t.Fatalf("grant audit rows %d after a rejected change", count)
	}
}

func TestOnlySuperAdminsReadTheAudit(t *testing.T) {
	setupACL(t)
	for i, purpose := range []string{entity.RetrievalPurposeDisplay, entity.RetrievalPurposeDisplay, entity.RetrievalPurposeTest} {
		ctx := reader
		if i == 2 {
			ctx = finAdmin
		}
		if err := RecordEmployeeRetrieval(ctx, purpose, []string{"ds-fin"}, "q", nil); err != nil {
			t.Fatal(err)
		}
	}
	if _, code, _ := ListRetrievalAudit(finAdmin, AuditQuery{}); code != common.CodeForbidden {
		t.Fatalf("department admin: code %v", code)
	}
	if _, code, _ := ListGrantAudit(reader, AuditQuery{}); code != common.CodeForbidden {
		t.Fatalf("reader: code %v", code)
	}
	all, _, err := ListRetrievalAudit(superAdmin, AuditQuery{})
	if err != nil || all.Total != 3 || len(all.Items) != 3 {
		t.Fatalf("super admin sees %+v (%v)", all, err)
	}
	mine, _, err := ListRetrievalAudit(superAdmin, AuditQuery{EmployeeID: userAlice, PageSize: 1})
	if err != nil || mine.Total != 2 || len(mine.Items) != 1 {
		t.Fatalf("filtered page %+v (%v)", mine, err)
	}
	tests, _, _ := ListRetrievalAudit(superAdmin, AuditQuery{Purpose: entity.RetrievalPurposeTest})
	if tests.Total != 1 {
		t.Fatalf("purpose filter total %d", tests.Total)
	}
}

func TestRetrievalAuditIsPurgedAfterRetention(t *testing.T) {
	db := setupACL(t)
	now := time.Now()
	old, recent := now.Add(-31*24*time.Hour).UnixMilli(), now.Add(-29*24*time.Hour).UnixMilli()
	for id, at := range map[string]int64{"old": old, "recent": recent} {
		at := at
		row := entity.RetrievalAudit{ID: id, TenantID: aclTenant, UserID: "u", EmployeeID: "e", Purpose: "display", Query: "q"}
		row.CreateTime = &at
		if err := db.Create(&row).Error; err != nil {
			t.Fatal(err)
		}
		// BeforeCreate may stamp the time; pin it.
		db.Model(&entity.RetrievalAudit{}).Where("id = ?", id).Update("create_time", at)
	}
	deleted, err := PurgeRetrievalAudit(context.Background(), dao.DB, 30, now)
	if err != nil || deleted != 1 {
		t.Fatalf("deleted %d (%v), want 1", deleted, err)
	}
	var left []string
	db.Model(&entity.RetrievalAudit{}).Pluck("id", &left)
	if len(left) != 1 || left[0] != "recent" {
		t.Fatalf("left %v", left)
	}
}

func TestDatasetCreationIsAudited(t *testing.T) {
	db := setupACL(t)
	owner := deptFin
	dataset := &entity.Knowledgebase{ID: "ds-new", OwnerDepartmentID: &owner, AllowedProviders: strp("deepseek")}
	if err := RecordDatasetCreatedGrants(finAdmin, db, dataset); err != nil {
		t.Fatal(err)
	}
	if err := RecordDatasetCreatedGrants(permission.WithIdentity(context.Background(), "ops", aclTenant), db, dataset); err != nil {
		t.Fatal(err)
	}
	var rows []entity.GrantAudit
	db.Find(&rows)
	if len(rows) != 1 || rows[0].After["created"] != true || rows[0].After["owner_department_id"] != deptFin ||
		rows[0].After["allowed_providers"] != "deepseek" {
		t.Fatalf("rows %+v", rows)
	}
}
