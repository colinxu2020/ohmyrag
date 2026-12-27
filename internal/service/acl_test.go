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
	"encoding/json"
	"net/url"
	"slices"
	"strings"
	"testing"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"

	"ragflow/internal/common"
	"ragflow/internal/dao"
	"ragflow/internal/entity"
	"ragflow/internal/permission"
	"ragflow/internal/phase1"
	"ragflow/internal/testutil"
)

const (
	deptRoot  = "00000000-0000-4000-8000-000000000001"
	deptSales = "00000000-0000-4000-8000-000000000002"
	deptFin   = "00000000-0000-4000-8000-000000000003"
	finGroup  = "00000000-0000-4000-8000-000000000010"
	salesTeam = "00000000-0000-4000-8000-000000000011"
	userAlice = "00000000-0000-4000-8000-000000000020"
	userGone  = "00000000-0000-4000-8000-000000000021"
	userBob   = "00000000-0000-4000-8000-000000000022"
	nobody    = "00000000-0000-4000-8000-000000000099"
	aclTenant = "acl-tenant"
)

// aclDirectory answers like phase1-server for a fixed set of principals.
type aclDirectory struct{ principals []phase1.Principal }

func (d *aclDirectory) Introspect(context.Context, string) (*phase1.Employee, error) {
	return nil, phase1.ErrInvalidToken
}

func (d *aclDirectory) ResolvePrincipals(_ context.Context, refs []phase1.PrincipalRef) ([]phase1.Principal, error) {
	var out []phase1.Principal
	for _, ref := range refs {
		for _, p := range d.principals {
			if p.Type == ref.Type && p.ID == ref.ID {
				out = append(out, p)
			}
		}
	}
	return out, nil
}

func (d *aclDirectory) SearchPrincipals(_ context.Context, q, principalType string, _ int, _ string) ([]phase1.Principal, error) {
	var out []phase1.Principal
	for _, p := range d.principals {
		if p.Active && strings.Contains(p.Name, q) && (principalType == "" || p.Type == principalType) {
			out = append(out, p)
		}
	}
	return out, nil
}

func strp(s string) *string { return &s }

func setupACL(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open("file:"+url.QueryEscape(t.Name())+"?mode=memory&cache=shared"),
		&gorm.Config{Logger: testutil.NewDBLogger()})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&entity.Knowledgebase{}, &entity.Document{}, &entity.UserTenant{}, &entity.ResourceGrant{},
		&entity.RetrievalAudit{}, &entity.GrantAudit{}, &entity.File2Document{}); err != nil {
		t.Fatal(err)
	}
	valid := string(entity.StatusValid)
	for _, row := range []any{
		&entity.Knowledgebase{ID: "ds-fin", UserID: "ops", CreatedBy: "ops", TenantID: aclTenant, Name: "finance",
			EmbdID: "e", Permission: "me", Status: &valid, OwnerDepartmentID: strp(deptFin), AllowedProviders: strp("deepseek")},
		&entity.Document{ID: "doc-1", KbID: "ds-fin", CreatedBy: "ops", Status: &valid, ParserConfig: entity.JSONMap{}, ACLMode: entity.ACLModeInherit},
		&entity.UserTenant{ID: "m-ops", UserID: "ops", TenantID: aclTenant, Role: "owner", Status: &valid},
	} {
		if err := db.Create(row).Error; err != nil {
			t.Fatal(err)
		}
	}
	directory := &aclDirectory{principals: []phase1.Principal{
		{Type: "department", ID: deptRoot, Name: "总公司", Active: true},
		{Type: "department", ID: deptSales, Name: "销售部", Active: true},
		{Type: "department", ID: deptFin, Name: "财务部", Active: true},
		{Type: "group", ID: finGroup, Name: "财务小组", OwnerDepartmentID: strp(deptFin), Active: true},
		{Type: "group", ID: salesTeam, Name: "销售小组", OwnerDepartmentID: strp(deptSales), Active: true},
		{Type: "user", ID: userAlice, Name: "Alice", Active: true},
		{Type: "user", ID: userBob, Name: "Bob", Active: true},
		{Type: "user", ID: userGone, Name: "Gone", Active: false},
	}}
	origDB, origDirectory := dao.DB, employeeDirectory
	dao.DB = db
	employeeDirectory = func() (employeeIntrospector, string) { return directory, aclTenant }
	t.Cleanup(func() { dao.DB, employeeDirectory = origDB, origDirectory })
	return db
}

func employeeCtx(user string, p permission.Principals) context.Context {
	return permission.WithPrincipals(permission.WithIdentity(context.Background(), user, aclTenant), p)
}

var (
	finAdmin = employeeCtx("fin-admin", permission.Principals{EmployeeID: "fa", Tags: []string{"u:fa", "d:" + deptFin},
		ManagedDepartmentIDs: []string{deptFin}})
	superAdmin = employeeCtx("boss", permission.Principals{EmployeeID: "boss", Tags: []string{"u:boss"}, SuperAdmin: true})
	reader     = employeeCtx("alice", permission.Principals{EmployeeID: userAlice, Tags: []string{"u:" + userAlice}})
)

func grantsOf(view *ACLView) []string {
	var out []string
	for _, g := range view.Grants {
		out = append(out, g.Type+":"+g.Name)
	}
	return out
}

func TestDepartmentAdminManagesDatasetGrants(t *testing.T) {
	setupACL(t)
	acl := NewACLService()

	view, code, err := acl.GetDatasetACL(finAdmin, "ds-fin")
	if err != nil || code != common.CodeSuccess {
		t.Fatalf("get: %v %v", code, err)
	}
	if view.OwnerDepartment == nil || view.OwnerDepartment.Name != "财务部" || len(view.Grants) != 0 ||
		!slices.Equal(view.AllowedProviders, []string{"deepseek"}) {
		t.Fatalf("initial view %+v", view)
	}

	grants := []ACLGrant{{"user", userAlice}, {"department", deptSales}, {"group", finGroup}, {"user", userAlice}}
	providers := []string{"OpenAI", "deepseek", "deepseek"}
	view, code, err = acl.UpdateDatasetACL(finAdmin, "ds-fin", UpdateACLRequest{Grants: &grants, AllowedProviders: &providers})
	if err != nil {
		t.Fatalf("update: %v %v", code, err)
	}
	// Sorted by tag (d:, g:, u:), duplicates dropped.
	if got := grantsOf(view); !slices.Equal(got, []string{"department:销售部", "group:财务小组", "user:Alice"}) {
		t.Fatalf("grants %v", got)
	}
	if !slices.Equal(view.AllowedProviders, []string{"deepseek", "openai"}) {
		t.Fatalf("providers %v", view.AllowedProviders)
	}

	// The grant takes effect for the reader at once.
	if err := permission.NewDatabaseChecker(dao.DB).CheckResource(reader,
		permission.ResourceRef{Kind: permission.ResourceKindDocument, ID: "doc-1"}, permission.OperationRead); err != nil {
		t.Fatalf("alice should now read doc-1: %v", err)
	}

	// A group outside the admin's scope needs a super admin...
	withSales := append(slices.Clone(grants), ACLGrant{"group", salesTeam})
	if _, code, _ := acl.UpdateDatasetACL(finAdmin, "ds-fin", UpdateACLRequest{Grants: &withSales}); code != common.CodeForbidden {
		t.Fatalf("outside group: code %v, want forbidden", code)
	}
	if _, _, err := acl.UpdateDatasetACL(superAdmin, "ds-fin", UpdateACLRequest{Grants: &withSales}); err != nil {
		t.Fatalf("super admin adds it: %v", err)
	}
	// ...but once there, the department admin may keep it when saving.
	if _, _, err := acl.UpdateDatasetACL(finAdmin, "ds-fin", UpdateACLRequest{Grants: &withSales}); err != nil {
		t.Fatalf("re-saving an existing outside group: %v", err)
	}

	for name, bad := range map[string][]ACLGrant{
		"unknown":       {{"user", nobody}},
		"disabled user": {{"user", userGone}},
		"not a uuid":    {{"user", "alice"}},
		"bad type":      {{"robot", userAlice}},
	} {
		if _, code, _ := acl.UpdateDatasetACL(finAdmin, "ds-fin", UpdateACLRequest{Grants: &bad}); code != common.CodeArgumentError {
			t.Errorf("%s: code %v, want argument error", name, code)
		}
	}
	kimi := []string{"kimi"}
	if _, code, _ := acl.UpdateDatasetACL(finAdmin, "ds-fin", UpdateACLRequest{AllowedProviders: &kimi}); code != common.CodeArgumentError {
		t.Errorf("unknown provider: code %v", code)
	}
	if _, code, _ := acl.UpdateDatasetACL(finAdmin, "ds-fin", UpdateACLRequest{OwnerDepartmentID: strp(deptSales)}); code != common.CodeForbidden {
		t.Errorf("moving the dataset out of the admin's scope: code %v", code)
	}
}

func TestGrantRefusalIdentifiesOnlyTheSubmittedReader(t *testing.T) {
	setupACL(t)
	svc := NewACLService()
	for _, test := range []struct {
		grant  ACLGrant
		reason string
	}{
		{ACLGrant{"group", salesTeam}, "group_out_of_scope"},
		{ACLGrant{"user", nobody}, "unknown_principal"},
		{ACLGrant{"user", userGone}, "disabled_user"},
	} {
		grants := []ACLGrant{{"user", userAlice}, {"user", userAlice}, test.grant}
		_, _, err := svc.UpdateDatasetACL(finAdmin, "ds-fin", UpdateACLRequest{Grants: &grants})
		refusal := RejectedGrant(err)
		if refusal == nil || refusal.Reason != test.reason || refusal.ACLGrant != test.grant {
			t.Fatalf("unexpected refusal for %v: %+v", test.grant, refusal)
		}
	}
	if _, _, err := svc.GetDatasetACL(reader, "ds-fin"); err == nil || RejectedGrant(err) != nil {
		t.Fatal("an inaccessible dataset is not a reader validation error")
	}
}

func TestOnlyManagersSeeGrants(t *testing.T) {
	setupACL(t)
	acl := NewACLService()
	if _, code, _ := acl.GetDatasetACL(reader, "ds-fin"); code != common.CodeForbidden && code != common.CodeNotFound {
		t.Fatalf("reader: code %v", code)
	}
	native := permission.WithIdentity(context.Background(), "ops", aclTenant)
	if _, code, _ := acl.GetDatasetACL(native, "ds-fin"); code != common.CodeForbidden {
		t.Fatalf("native user: code %v", code)
	}
	if _, code, _ := acl.SearchPrincipals(reader, "部", "", 10); code != common.CodeForbidden {
		t.Fatalf("ordinary employees cannot search principals: code %v", code)
	}
}

func TestDocumentOverride(t *testing.T) {
	setupACL(t)
	acl := NewACLService()
	override := entity.ACLModeOverride
	grants := []ACLGrant{{"user", userBob}}
	none := []string{}
	view, _, err := acl.UpdateDocumentACL(finAdmin, "doc-1", UpdateACLRequest{ACLMode: &override, Grants: &grants, AllowedProviders: &none})
	if err != nil {
		t.Fatal(err)
	}
	if view.ACLMode != entity.ACLModeOverride || view.DatasetID != "ds-fin" || len(view.AllowedProviders) != 0 ||
		len(view.Grants) != 1 || view.Grants[0].Name != "Bob" {
		t.Fatalf("view %+v", view)
	}
	bob := employeeCtx("bob", permission.Principals{EmployeeID: userBob, Tags: []string{"u:" + userBob}})
	if err := permission.NewDatabaseChecker(dao.DB).CheckResource(bob,
		permission.ResourceRef{Kind: permission.ResourceKindDocument, ID: "doc-1"}, permission.OperationRead); err != nil {
		t.Fatalf("bob reads the overriding document: %v", err)
	}
	bad := "private"
	if _, code, _ := acl.UpdateDocumentACL(finAdmin, "doc-1", UpdateACLRequest{ACLMode: &bad}); code != common.CodeArgumentError {
		t.Fatalf("bad mode: code %v", code)
	}
	if _, code, _ := acl.UpdateDocumentACL(finAdmin, "doc-1", UpdateACLRequest{OwnerDepartmentID: strp(deptFin)}); code != common.CodeArgumentError {
		t.Fatalf("owner on a document: code %v", code)
	}
}

func TestSearchOffersOnlyManageableGroups(t *testing.T) {
	setupACL(t)
	acl := NewACLService()
	found, _, err := NewACLService().SearchPrincipals(finAdmin, "小组", "", 10)
	if err != nil || len(found) != 1 || found[0].ID != finGroup {
		t.Fatalf("department admin sees %+v (%v)", found, err)
	}
	all, _, err := acl.SearchPrincipals(superAdmin, "小组", "group", 10)
	if err != nil || len(all) != 2 {
		t.Fatalf("super admin sees %+v (%v)", all, err)
	}
}

func TestNewDatasetOwnership(t *testing.T) {
	setupACL(t)
	if _, _, code, _ := NewDatasetOwnership(finAdmin, nil, nil); code != common.CodeArgumentError {
		t.Fatalf("department admin without owner: code %v", code)
	}
	if _, _, code, _ := NewDatasetOwnership(finAdmin, strp(deptSales), nil); code != common.CodeForbidden {
		t.Fatalf("department admin naming another department: code %v", code)
	}
	owner, providers, _, err := NewDatasetOwnership(finAdmin, strp(deptFin), nil)
	if err != nil || owner == nil || *owner != deptFin || providers != entity.DefaultAllowedProviders {
		t.Fatalf("owner=%v providers=%q err=%v", owner, providers, err)
	}
	if owner, providers, _, err := NewDatasetOwnership(superAdmin, nil, []string{}); err != nil || owner != nil || providers != "" {
		t.Fatalf("super admin, no owner, no providers: %v %q %v", owner, providers, err)
	}
	native := permission.WithIdentity(context.Background(), "ops", aclTenant)
	if _, _, code, _ := NewDatasetOwnership(native, strp(deptFin), nil); code != common.CodeArgumentError {
		t.Fatalf("native user setting an owner: code %v", code)
	}
}

func TestDocumentACLShowsEffectiveGrantsAndRejectsHiddenEdits(t *testing.T) {
	setupACL(t)
	acl := NewACLService()
	group := []ACLGrant{{Type: "group", ID: finGroup}}
	ds, _, err := acl.UpdateDatasetACL(finAdmin, "ds-fin", UpdateACLRequest{Grants: &group})
	if err != nil {
		t.Fatal(err)
	}
	doc, _, err := acl.GetDocumentACL(finAdmin, "doc-1")
	if err != nil || doc.Inherited == nil || len(doc.Grants) != 0 || len(doc.Effective.Grants) != 1 || doc.Effective.Grants[0].ID != finGroup || !slices.Equal(doc.Effective.AllowedProviders, []string{"deepseek"}) {
		t.Fatalf("inherit: %+v %v", doc, err)
	}
	person := []ACLGrant{{Type: "user", ID: userBob}}
	if _, code, _ := acl.UpdateDocumentACL(finAdmin, "doc-1", UpdateACLRequest{Grants: &person}); code != common.CodeArgumentError {
		t.Fatalf("hidden grant: %v", code)
	}
	empty := []string{}
	if _, _, err := acl.UpdateDatasetACL(finAdmin, "ds-fin", UpdateACLRequest{Revision: ds.Revision, AllowedProviders: &empty}); err != nil {
		t.Fatal(err)
	}
	req := UpdateACLRequest{Revision: doc.Revision, ACLMode: strp("override"), Grants: &person, AllowedProviders: &empty}
	if _, code, _ := acl.UpdateDocumentACL(finAdmin, "doc-1", req); code != common.CodeConflict {
		t.Fatalf("stale parent: %v", code)
	}
	if _, code, _ := acl.UpdateDatasetACL(finAdmin, "ds-fin", UpdateACLRequest{Revision: ds.Revision, Grants: &person}); code != common.CodeConflict {
		t.Fatalf("stale dataset: %v", code)
	}
	doc, _, err = acl.GetDocumentACL(finAdmin, "doc-1")
	if err != nil {
		t.Fatal(err)
	}
	req.Revision = doc.Revision
	saved, _, err := acl.UpdateDocumentACL(finAdmin, "doc-1", req)
	if err != nil || len(saved.Effective.Grants) != 1 || saved.Effective.Grants[0].ID != userBob || len(saved.Effective.AllowedProviders) != 0 || saved.Revision == req.Revision {
		t.Fatalf("override: %+v %v", saved, err)
	}
	if _, code, _ := acl.UpdateDocumentACL(finAdmin, "doc-1", req); code != common.CodeConflict {
		t.Fatalf("stale document: %v", code)
	}
	back, _, err := acl.UpdateDocumentACL(finAdmin, "doc-1", UpdateACLRequest{Revision: saved.Revision, ACLMode: strp("inherit")})
	if err != nil || len(back.Grants) != 0 || len(back.Effective.Grants) != 1 || back.Effective.Grants[0].ID != finGroup || len(back.Effective.AllowedProviders) != 0 {
		t.Fatalf("reset: %+v %v", back, err)
	}
}

func TestAccessPickerShowsOnlyManagedResources(t *testing.T) {
	db := setupACL(t)
	if _, code, _ := ListACLResources(reader, "", "", 1); code != common.CodeForbidden {
		t.Fatal("reader in admin directory")
	}
	page, _, err := ListACLResources(finAdmin, "", "", 1)
	if err != nil || len(page.Items) != 1 || page.Items[0].ID != "ds-fin" {
		t.Fatalf("datasets %+v %v", page, err)
	}
	if err = db.Model(&entity.Document{}).Where("id = ?", "doc-1").Update("name", "one_100%").Error; err != nil {
		t.Fatal(err)
	}
	page, _, err = ListACLResources(finAdmin, "ds-fin", "_100%", 1)
	if err != nil || len(page.Items) != 1 || page.Items[0].ID != "doc-1" || page.Items[0].Mode != "inherit" {
		t.Fatalf("documents %+v %v", page, err)
	}
	if err = db.Model(&entity.Knowledgebase{}).Where("id = ?", "ds-fin").Update("owner_department_id", deptSales).Error; err != nil {
		t.Fatal(err)
	}
	page, _, err = ListACLResources(finAdmin, "ds-fin", "", 1)
	if err != nil || len(page.Items) > 0 {
		t.Fatalf("transferred documents %+v %v", page, err)
	}
}

func TestInheritedDocumentRejectsExplicitEmptyGrantsAndModels(t *testing.T) {
	setupACL(t)
	svc := NewACLService()
	readers := []ACLGrant{{Type: "group", ID: finGroup}}
	if _, _, err := svc.UpdateDatasetACL(finAdmin, "ds-fin", UpdateACLRequest{Grants: &readers}); err != nil {
		t.Fatal(err)
	}
	for _, req := range []UpdateACLRequest{
		{Grants: &[]ACLGrant{}},
		{AllowedProviders: &[]string{}},
		{ACLMode: strp("inherit"), AllowedProviders: &[]string{}},
	} {
		if _, code, _ := svc.UpdateDocumentACL(finAdmin, "doc-1", req); code != common.CodeArgumentError {
			t.Fatalf("accepted ignored update: %v", code)
		}
	}
	view, _, err := svc.GetDocumentACL(finAdmin, "doc-1")
	if err != nil || len(view.Effective.Grants) != 1 || !slices.Equal(view.Effective.AllowedProviders, []string{"deepseek"}) {
		t.Fatalf("unexpected policy: %v %v", view, err)
	}
}

func TestDocumentACLTracksRenameAndReactivation(t *testing.T) {
	db := setupACL(t)
	svc := NewACLService()
	update := func(name, status string) {
		t.Helper()
		if err := db.Model(&entity.Document{}).Where("id = ?", "doc-1").Updates(map[string]any{"name": name, "status": status}).Error; err != nil {
			t.Fatal(err)
		}
	}
	update("old", "0")
	for _, change := range [][2]string{{"new", "0"}, {"new", "1"}} {
		view, _, err := svc.GetDocumentACL(finAdmin, "doc-1")
		if err != nil {
			t.Fatal(err)
		}
		update(change[0], change[1])
		if _, code, _ := svc.UpdateDocumentACL(finAdmin, "doc-1", UpdateACLRequest{Revision: view.Revision, ACLMode: strp("override")}); code != common.CodeConflict {
			t.Fatalf("accepted stale edit after %v: %v", change, code)
		}
		reloaded, _, err := svc.GetDocumentACL(finAdmin, "doc-1")
		if err != nil || reloaded.Name != change[0] || reloaded.Status != change[1] {
			t.Fatalf("reload %v: %+v %v", change, reloaded, err)
		}
	}
}

func TestACLWritesLockInDeleteOrderBeforeReadingGrants(t *testing.T) {
	db := setupACL(t)
	var queries []string
	err := db.Callback().Query().Before("gorm:query").Register("test:record_access_lock", func(q *gorm.DB) {
		lock := ""
		if _, ok := q.Statement.Clauses["FOR"]; ok {
			lock = " locked"
		}
		queries = append(queries, q.Statement.Table+lock)
	})
	if err != nil {
		t.Fatal(err)
	}
	err = db.Transaction(func(tx *gorm.DB) error {
		_, err := readACL(finAdmin, tx, entity.GrantResourceDocument, "doc-1", true)
		return err
	})
	if err != nil || len(queries) < 2 || queries[0] != "document locked" || queries[1] != "knowledgebase locked" {
		t.Fatalf("first queries %v, error %v", queries, err)
	}
}

func TestACLManagementRespectsRequiredGroup(t *testing.T) {
	db := setupACL(t)
	if err := db.Exec("UPDATE knowledgebase SET required_group_id=? WHERE id=?", finGroup, "ds-fin").Error; err != nil {
		t.Fatal(err)
	}
	acl := NewACLService()
	for _, ctx := range []context.Context{superAdmin, finAdmin} {
		for _, id := range []string{"", "ds-fin"} {
			page, _, err := ListACLResources(ctx, id, "", 1)
			if err != nil || len(page.Items) != 0 {
				t.Fatalf("picker returned %v %v", page, err)
			}
		}
		if _, _, err := acl.GetDatasetACL(ctx, "ds-fin"); err == nil {
			t.Fatal("dataset grant visible")
		}
		if _, _, err := acl.GetDocumentACL(ctx, "doc-1"); err == nil {
			t.Fatal("document grant visible")
		}
	}
	member := employeeCtx("boss", permission.Principals{EmployeeID: "boss", SuperAdmin: true, Tags: []string{"g:" + finGroup}})
	page, _, err := ListACLResources(member, "ds-fin", "", 1)
	if err != nil || len(page.Items) != 1 {
		t.Fatalf("member picker %v %v", page, err)
	}
	ds, _, err := acl.GetDatasetACL(member, "ds-fin")
	if err != nil {
		t.Fatal(err)
	}
	doc, _, err := acl.GetDocumentACL(member, "doc-1")
	if err != nil {
		t.Fatal(err)
	}
	override, _, err := acl.UpdateDocumentACL(member, "doc-1", UpdateACLRequest{
		Revision: doc.Revision, ACLMode: strp("override"), Grants: &[]ACLGrant{{Type: "user", ID: userAlice}},
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, view := range []*ACLView{ds, doc, override} {
		body, err := json.Marshal(view)
		if err != nil || !strings.Contains(string(body), `"dataset_group_required":true`) {
			t.Fatalf("missing group prerequisite on %s: %v", view.ResourceID, err)
		}
		if view.DatasetGroupName != "财务小组" || strings.Contains(string(body), finGroup) {
			t.Fatal("the prerequisite should show the managed name without exposing the group ID")
		}
	}
	if _, _, err := acl.GetDocumentACL(superAdmin, "doc-1"); err == nil {
		t.Fatal("a document override must not remove the dataset prerequisite")
	}
}

// RequiredGroupID is read-only in GORM. Seed the operator-managed column
// directly in the test database and verify the value the service will read.
func setACLRequiredGroup(t *testing.T, db *gorm.DB, datasetID, groupID string) {
	t.Helper()
	result := db.Exec("UPDATE knowledgebase SET required_group_id = ? WHERE id = ?", groupID, datasetID)
	if result.Error != nil {
		t.Fatal(result.Error)
	}
	if result.RowsAffected != 1 {
		t.Fatalf("setting required group on %q affected %d rows, want 1", datasetID, result.RowsAffected)
	}
	var dataset entity.Knowledgebase
	if err := db.Select("required_group_id").Take(&dataset, "id = ?", datasetID).Error; err != nil {
		t.Fatal(err)
	}
	if dataset.RequiredGroupID == nil || *dataset.RequiredGroupID != groupID {
		t.Fatalf("dataset %q did not retain the required group", datasetID)
	}
}

func TestACLGroupOutsideManagementScopeHidesName(t *testing.T) {
	db := setupACL(t)
	setACLRequiredGroup(t, db, "ds-fin", salesTeam)
	member := employeeCtx("fin-admin", permission.Principals{EmployeeID: "fa", ManagedDepartmentIDs: []string{deptFin}, Tags: []string{"g:" + salesTeam}})
	view, _, err := NewACLService().GetDocumentACL(member, "doc-1")
	if err != nil || !view.DatasetGroupRequired || view.DatasetGroupName != "" {
		t.Fatalf("unexpected prerequisite %+v: %v", view, err)
	}
}

func TestDocumentACLReportsAdditionalSourceRestriction(t *testing.T) {
	db := setupACL(t)
	member := employeeCtx("boss", permission.Principals{EmployeeID: "boss", SuperAdmin: true, Tags: []string{"g:" + salesTeam}})
	svc := NewACLService()
	before, _, err := svc.GetDocumentACL(member, "doc-1")
	if err != nil || before.SourceGroupRequired {
		t.Fatalf("unlinked document %+v: %v", before, err)
	}
	for _, row := range []any{
		&entity.Knowledgebase{ID: "other", TenantID: aclTenant, CreatedBy: "ops", UserID: "ops", Name: "other", EmbdID: "e"},
		&entity.Document{ID: "doc-2", KbID: "other", CreatedBy: "ops", ParserConfig: entity.JSONMap{}},
		&entity.File2Document{ID: "link-1", FileID: strp("source"), DocumentID: strp("doc-1")},
		&entity.File2Document{ID: "link-2", FileID: strp("source"), DocumentID: strp("doc-2")},
	} {
		if err := db.Create(row).Error; err != nil {
			t.Fatal(err)
		}
	}
	setACLRequiredGroup(t, db, "other", salesTeam)
	view, _, err := svc.GetDocumentACL(member, "doc-1")
	if err != nil || !view.SourceGroupRequired || view.DatasetGroupRequired || view.Revision == before.Revision {
		t.Fatalf("linked document %+v: %v", view, err)
	}
	body, err := json.Marshal(view)
	if err != nil || strings.Contains(string(body), salesTeam) || strings.Contains(string(body), "销售小组") {
		t.Fatal("a shared source must not disclose other groups")
	}
	if _, _, err := svc.GetDocumentACL(superAdmin, "doc-1"); err == nil {
		t.Fatal("a non-member must not read the linked document's grants")
	}
}

func TestRequiredGroupChangeInvalidatesGrantEditors(t *testing.T) {
	db := setupACL(t)
	svc := NewACLService()
	admin := employeeCtx("boss", permission.Principals{EmployeeID: "boss", Tags: []string{"g:" + finGroup}, SuperAdmin: true})
	ds, _, err := svc.GetDatasetACL(admin, "ds-fin")
	if err != nil {
		t.Fatal(err)
	}
	doc, _, err := svc.GetDocumentACL(admin, "doc-1")
	if err != nil {
		t.Fatal(err)
	}
	if ds.DatasetGroupRequired || doc.DatasetGroupRequired {
		t.Fatal("an unrestricted dataset must not show a membership requirement")
	}
	if err := db.Exec("UPDATE knowledgebase SET required_group_id=? WHERE id=?", finGroup, "ds-fin").Error; err != nil {
		t.Fatal(err)
	}
	if _, code, _ := svc.UpdateDatasetACL(admin, "ds-fin", UpdateACLRequest{Revision: ds.Revision, Grants: &[]ACLGrant{}}); code != common.CodeConflict {
		t.Fatalf("dataset edit: %v", code)
	}
	if _, code, _ := svc.UpdateDocumentACL(admin, "doc-1", UpdateACLRequest{Revision: doc.Revision, ACLMode: strp("override")}); code != common.CodeConflict {
		t.Fatalf("document edit: %v", code)
	}
}
