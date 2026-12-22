//
// Copyright 2026 The ohmyrag Authors. All Rights Reserved.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package permission

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"testing"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"

	"ragflow/internal/entity"
	"ragflow/internal/testutil"
)

const (
	company = "company-tenant"
	other   = "other-tenant"
)

// grantWorld is a small company:
//
//	ds-sales   (company, owned by dept-sales, granted to d:dept-sales)
//	  sales-1  inherits               -> readable by Sales
//	  sales-2  overrides, no grants   -> readable by nobody but managers
//	ds-finance (company, owned by dept-fin, no dataset grants)
//	  fin-1    inherits               -> managers only
//	  fin-2    overrides, granted u:alice
//	ds-other   (another tenant, granted to d:dept-sales) -> never for employees
//	  other-1  inherits
type grantWorld struct {
	t       *testing.T
	db      *gorm.DB
	checker *Checker
}

func newGrantWorld(t *testing.T) *grantWorld {
	t.Helper()
	db, err := gorm.Open(sqlite.Open("file:"+url.QueryEscape(t.Name())+"?mode=memory&cache=shared"),
		&gorm.Config{Logger: testutil.NewDBLogger()})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	if err := db.AutoMigrate(&entity.Knowledgebase{}, &entity.Document{}, &entity.File2Document{}, &entity.UserTenant{}, &entity.ResourceGrant{}); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	valid := string(entity.StatusValid)
	dataset := func(id, tenant, ownerDept string) entity.Knowledgebase {
		return entity.Knowledgebase{ID: id, UserID: "native-owner", CreatedBy: "native-owner", TenantID: tenant,
			Name: id, EmbdID: "embedding", Permission: string(entity.TenantPermissionTeam), Status: &valid,
			OwnerDepartmentID: &ownerDept, AllowedProviders: ptr(entity.DefaultAllowedProviders)}
	}
	document := func(id, datasetID, mode string) entity.Document {
		return entity.Document{ID: id, KbID: datasetID, UserID: "native-owner", CreatedBy: "native-owner",
			Status: &valid, ParserConfig: entity.JSONMap{}, ACLMode: mode}
	}
	rows := []any{
		ptr(dataset("ds-sales", company, "dept-sales")),
		ptr(dataset("ds-finance", company, "dept-fin")),
		ptr(dataset("ds-other", other, "dept-sales")),
		ptr(document("sales-1", "ds-sales", entity.ACLModeInherit)),
		ptr(document("sales-2", "ds-sales", entity.ACLModeOverride)),
		ptr(document("fin-1", "ds-finance", entity.ACLModeInherit)),
		ptr(document("fin-2", "ds-finance", entity.ACLModeOverride)),
		ptr(document("other-1", "ds-other", entity.ACLModeInherit)),
		&entity.ResourceGrant{ID: "g1", ResourceKind: entity.GrantResourceDataset, ResourceID: "ds-sales", PrincipalTag: "d:dept-sales"},
		&entity.ResourceGrant{ID: "g2", ResourceKind: entity.GrantResourceDocument, ResourceID: "fin-2", PrincipalTag: "u:alice"},
		&entity.ResourceGrant{ID: "g3", ResourceKind: entity.GrantResourceDataset, ResourceID: "ds-other", PrincipalTag: "d:dept-sales"},
	}
	// Every tenant needs an active owner; employees are normal members.
	rows = append(rows, &entity.UserTenant{ID: "m-native-owner", UserID: "native-owner", TenantID: company,
		Role: string(RoleOwner), Status: &valid})
	for _, member := range []string{"alice", "bob", "boss", "eve"} {
		rows = append(rows, &entity.UserTenant{ID: "m-" + member, UserID: member, TenantID: company,
			Role: string(RoleNormal), Status: &valid})
	}
	rows = append(rows, &entity.UserTenant{ID: "m-owner-other", UserID: "native-owner", TenantID: other,
		Role: string(RoleOwner), Status: &valid})
	for _, row := range rows {
		if err := db.Create(row).Error; err != nil {
			t.Fatalf("seed %T: %v", row, err)
		}
	}
	return &grantWorld{t: t, db: db, checker: NewDatabaseChecker(db)}
}

func ptr[T any](value T) *T { return &value }

var (
	alice = Principals{EmployeeID: "alice", Tags: []string{"u:alice", "d:root", "d:dept-sales"}}
	bob   = Principals{EmployeeID: "bob", Tags: []string{"u:bob", "d:root", "d:dept-fin"},
		ManagedDepartmentIDs: []string{"dept-fin"}}
	boss = Principals{EmployeeID: "boss", Tags: []string{"u:boss", "d:root"}, SuperAdmin: true}
	eve  = Principals{EmployeeID: "eve", Tags: []string{"u:eve", "d:root", "d:dept-hr"}}
)

func as(user string, principals Principals) context.Context {
	return WithPrincipals(WithIdentity(context.Background(), user, company), principals)
}

func (w *grantWorld) readable(ctx context.Context, kind ResourceKind, id string) bool {
	w.t.Helper()
	err := w.checker.CheckResource(ctx, ResourceRef{Kind: kind, ID: id}, OperationRead)
	if err != nil && !errors.Is(err, ErrPermissionDenied) && !errors.Is(err, ErrResourceNotFound) &&
		!errors.Is(err, ErrMembershipNotFound) {
		w.t.Fatalf("CheckResource(%s %s): unexpected error %v", kind, id, err)
	}
	return err == nil
}

func (w *grantWorld) listedDatasets(ctx context.Context) []string {
	w.t.Helper()
	scope, err := w.checker.QueryScope(ctx, ScopeQuery{Kind: ResourceKindDataset, Operation: OperationRead})
	if err != nil {
		w.t.Fatalf("QueryScope(datasets): %v", err)
	}
	var ids []string
	if err := scope.Apply(w.db.Model(&entity.Knowledgebase{})).Order("knowledgebase.id").
		Pluck("knowledgebase.id", &ids).Error; err != nil {
		w.t.Fatalf("list datasets: %v", err)
	}
	return ids
}

func (w *grantWorld) readableDocuments(ctx context.Context, candidates []string) []string {
	w.t.Helper()
	ids, err := ListReadableDocumentIDs(ctx, w.db, []string{"ds-sales", "ds-finance", "ds-other"}, candidates)
	if err != nil {
		w.t.Fatalf("ListReadableDocumentIDs: %v", err)
	}
	slices.Sort(ids)
	return ids
}

func TestEmployeeReadsFollowGrants(t *testing.T) {
	w := newGrantWorld(t)
	ctx := as("alice", alice)

	want := map[string]bool{"sales-1": true, "sales-2": false, "fin-1": false, "fin-2": true, "other-1": false}
	for id, ok := range want {
		if got := w.readable(ctx, ResourceKindDocument, id); got != ok {
			t.Errorf("alice read %s = %v, want %v", id, got, ok)
		}
	}
	if !w.readable(ctx, ResourceKindDataset, "ds-finance") {
		t.Error("a dataset with a readable overriding document must be readable")
	}
	if w.readable(ctx, ResourceKindDataset, "ds-other") {
		t.Error("a dataset in another tenant must never be readable, even with a matching grant")
	}
	if got := w.listedDatasets(ctx); !slices.Equal(got, []string{"ds-finance", "ds-sales"}) {
		t.Errorf("alice lists %v", got)
	}
	if got := w.readableDocuments(ctx, nil); !slices.Equal(got, []string{"fin-2", "sales-1"}) {
		t.Errorf("alice readable documents %v", got)
	}
	if got := w.readableDocuments(ctx, []string{"sales-1", "sales-2", "other-1"}); !slices.Equal(got, []string{"sales-1"}) {
		t.Errorf("candidates narrowed to %v", got)
	}
	if err := w.checker.CheckResource(ctx, ResourceRef{Kind: ResourceKindDataset, ID: "ds-sales"}, OperationUpdate); !errors.Is(err, ErrPermissionDenied) {
		t.Errorf("a reader must not update the dataset: %v", err)
	}
}

func TestDepartmentAdminManagesOwnedDatasetsOnly(t *testing.T) {
	w := newGrantWorld(t)
	ctx := as("bob", bob)
	for _, id := range []string{"fin-1", "fin-2"} {
		if !w.readable(ctx, ResourceKindDocument, id) {
			t.Errorf("bob manages ds-finance and must read %s", id)
		}
	}
	if w.readable(ctx, ResourceKindDocument, "sales-1") {
		t.Error("bob has no grant on ds-sales")
	}
	for _, op := range []Operation{OperationUpdate, OperationDelete, OperationCreate} {
		if err := w.checker.CheckResource(ctx, ResourceRef{Kind: ResourceKindDataset, ID: "ds-finance"}, op); err != nil {
			t.Errorf("bob %s ds-finance: %v", op, err)
		}
	}
	if err := w.checker.CheckResource(ctx, ResourceRef{Kind: ResourceKindDataset, ID: "ds-sales"}, OperationUpdate); err == nil {
		t.Error("bob must not manage ds-sales")
	}
	if got := w.listedDatasets(ctx); !slices.Equal(got, []string{"ds-finance"}) {
		t.Errorf("bob lists %v", got)
	}
	if got := w.readableDocuments(ctx, nil); !slices.Equal(got, []string{"fin-1", "fin-2"}) {
		t.Errorf("bob readable documents %v", got)
	}
}

func TestSuperAdminSeesTheCompanyTenantOnly(t *testing.T) {
	w := newGrantWorld(t)
	ctx := as("boss", boss)
	if got := w.listedDatasets(ctx); !slices.Equal(got, []string{"ds-finance", "ds-sales"}) {
		t.Errorf("super admin lists %v", got)
	}
	if got := w.readableDocuments(ctx, nil); !slices.Equal(got, []string{"fin-1", "fin-2", "sales-1", "sales-2"}) {
		t.Errorf("super admin readable documents %v", got)
	}
	if w.readable(ctx, ResourceKindDocument, "other-1") {
		t.Error("super admin must not cross into another tenant")
	}
}

func TestEmployeeWithoutGrantsSeesNothing(t *testing.T) {
	w := newGrantWorld(t)
	ctx := as("eve", eve)
	if got := w.listedDatasets(ctx); len(got) != 0 {
		t.Errorf("eve lists %v", got)
	}
	if got := w.readableDocuments(ctx, nil); len(got) != 0 {
		t.Errorf("eve readable documents %v", got)
	}
	// Even a team-visible dataset of her own tenant stays closed: grants, not visibility, decide.
	if w.readable(ctx, ResourceKindDocument, "sales-1") {
		t.Error("eve must not read sales-1")
	}
}

func TestGrantChangesApplyToTheNextCheck(t *testing.T) {
	w := newGrantWorld(t)
	ctx := as("alice", alice)
	if !w.readable(ctx, ResourceKindDocument, "sales-1") {
		t.Fatal("precondition: alice reads sales-1")
	}
	if err := w.db.Where("id = ?", "g1").Delete(&entity.ResourceGrant{}).Error; err != nil {
		t.Fatal(err)
	}
	if w.readable(ctx, ResourceKindDocument, "sales-1") {
		t.Error("revoked dataset grant must apply at once")
	}
	if got := w.readableDocuments(ctx, nil); !slices.Equal(got, []string{"fin-2"}) {
		t.Errorf("after revocation alice reads %v", got)
	}
	// Switching a document to override takes it away from dataset-level readers.
	if err := w.db.Model(&entity.Document{}).Where("id = ?", "fin-2").Update("acl_mode", entity.ACLModeInherit).Error; err != nil {
		t.Fatal(err)
	}
	if w.readable(ctx, ResourceKindDocument, "fin-2") {
		t.Error("fin-2 now inherits ds-finance, which alice has no grant on")
	}
}

func TestNativeUsersKeepCommunityRules(t *testing.T) {
	w := newGrantWorld(t)
	ctx := WithIdentity(context.Background(), "native-owner", company)
	for _, id := range []string{"sales-1", "sales-2", "fin-1"} {
		if !w.readable(ctx, ResourceKindDocument, id) {
			t.Errorf("the native owner keeps community access to %s", id)
		}
	}
}

// Searching needs "use" on every dataset; readers have it, managing does not come with it.
func TestReadersMaySearchButNotManage(t *testing.T) {
	w := newGrantWorld(t)
	reader := as("alice", alice)
	for _, id := range []string{"ds-sales", "ds-finance"} {
		if err := w.checker.CheckResource(reader, ResourceRef{Kind: ResourceKindDataset, ID: id}, OperationUse); err != nil {
			t.Errorf("alice must be able to search %s: %v", id, err)
		}
	}
	for _, op := range []Operation{OperationUpdate, OperationDelete, OperationShare, OperationCreate} {
		if err := w.checker.CheckResource(reader, ResourceRef{Kind: ResourceKindDataset, ID: "ds-sales"}, op); err == nil {
			t.Errorf("a reader must not %s the dataset", op)
		}
	}
	if err := w.checker.CheckResource(as("eve", eve), ResourceRef{Kind: ResourceKindDataset, ID: "ds-sales"}, OperationUse); err == nil {
		t.Error("an employee without grants must not search the dataset")
	}
}

// A dataset document's raw file follows the dataset, not its uploader.
func TestDatasetFilesFollowManagement(t *testing.T) {
	w := newGrantWorld(t)
	if err := w.db.AutoMigrate(&entity.File{}, &entity.File2Document{}); err != nil {
		t.Fatal(err)
	}
	rows := []any{
		&entity.File{ID: "raw-fin-1", ParentID: "alice-root", TenantID: company, CreatedBy: "alice", Name: "fin-1.pdf", Type: "pdf"},
		&entity.File{ID: "alice-notes", ParentID: "alice-root", TenantID: company, CreatedBy: "alice", Name: "notes.txt", Type: "txt"},
		&entity.File2Document{ID: "map-1", FileID: ptr("raw-fin-1"), DocumentID: ptr("fin-1")},
	}
	for _, row := range rows {
		if err := w.db.Create(row).Error; err != nil {
			t.Fatal(err)
		}
	}
	if w.readable(as("alice", alice), ResourceKindFile, "raw-fin-1") {
		t.Error("the uploader no longer managing ds-finance must not open its raw file")
	}
	if !w.readable(as("bob", bob), ResourceKindFile, "raw-fin-1") {
		t.Error("ds-finance's manager opens its raw files")
	}
	if !w.readable(as("alice", alice), ResourceKindFile, "alice-notes") {
		t.Error("a personal file stays with its owner")
	}
	if w.readable(as("bob", bob), ResourceKindFile, "alice-notes") {
		t.Error("nobody else opens a personal file")
	}
}

func TestInactiveEmployeeDocumentsAgreeAcrossReadPaths(t *testing.T) {
	w := newGrantWorld(t)
	if err := w.db.Model(&entity.Document{}).Where("id = ?", "sales-1").Update("status", string(entity.StatusInvalid)).Error; err != nil {
		t.Fatal(err)
	}
	// boss holds a grant, so the inactive status is the only thing hiding the document.
	if err := w.db.Create(&entity.ResourceGrant{ID: "g-boss-sales", ResourceKind: entity.GrantResourceDataset,
		ResourceID: "ds-sales", PrincipalTag: "u:boss"}).Error; err != nil {
		t.Fatal(err)
	}
	for _, ctx := range []context.Context{as("alice", alice), toModel(as("boss", boss), "deepseek")} {
		if w.readable(ctx, ResourceKindDocument, "sales-1") || len(w.readableDocuments(ctx, []string{"sales-1"})) != 0 {
			t.Fatal("inactive document readable")
		}
		scope, err := w.checker.QueryScope(ctx, ScopeQuery{Kind: ResourceKindDocument, Parent: ResourceRef{Kind: ResourceKindDataset, ID: "ds-sales"}, Operation: OperationRead})
		if err != nil {
			t.Fatal(err)
		}
		var n int64
		if err = scope.Apply(w.db.Table("document")).Where("document.id = ?", "sales-1").Count(&n).Error; err != nil || n != 0 {
			t.Fatalf("inactive document listed: %d %v", n, err)
		}
	}
	if err := w.checker.CheckResource(as("boss", boss), ResourceRef{Kind: ResourceKindDocument, ID: "sales-1"}, OperationUpdate); err != nil {
		t.Fatalf("manager must still be able to restore the document: %v", err)
	}
}

const requiredGroup = "11111111-1111-4111-8111-111111111111"

func requireFinanceGroup(t *testing.T, w *grantWorld) {
	t.Helper()
	if err := w.db.Exec("UPDATE knowledgebase SET required_group_id = ? WHERE id = ?", requiredGroup, "ds-finance").Error; err != nil {
		t.Fatal(err)
	}
	if err := w.db.Create(&entity.ResourceGrant{ID: "test-group", ResourceKind: entity.GrantResourceDataset, ResourceID: "ds-finance", PrincipalTag: "g:" + requiredGroup}).Error; err != nil {
		t.Fatal(err)
	}
}

func TestRequiredDatasetGroupAppliesBeforeAllGrants(t *testing.T) {
	w := newGrantWorld(t)
	requireFinanceGroup(t, w)
	wrong := boss
	wrong.Tags = []string{"u:" + requiredGroup, "d:" + requiredGroup, "g:tests", "g:22222222-2222-4222-8222-222222222222"}
	// Everyone holds a grant, so only the required group can block them.
	for i, tag := range []string{"u:bob", "u:boss", "u:" + requiredGroup} {
		grant := &entity.ResourceGrant{ID: fmt.Sprintf("test-own-%d", i), ResourceKind: entity.GrantResourceDataset,
			ResourceID: "ds-finance", PrincipalTag: tag}
		if err := w.db.Create(grant).Error; err != nil {
			t.Fatal(err)
		}
	}
	for _, p := range []Principals{alice, bob, boss, wrong} {
		ctx := as(p.EmployeeID, p)
		if slices.Contains(w.listedDatasets(ctx), "ds-finance") || w.readable(ctx, ResourceKindDataset, "ds-finance") ||
			w.readable(ctx, ResourceKindDocument, "fin-1") || w.readable(ctx, ResourceKindDocument, "fin-2") {
			t.Errorf("%s without mandatory membership got protected data", p.EmployeeID)
		}
		model := WithModelProvider(ctx, "deepseek")
		datasets, err := ModelDatasetIDs(model, w.db)
		if err != nil || slices.Contains(datasets, "ds-finance") {
			t.Errorf("discovery for %s = %v, %v", p.EmployeeID, datasets, err)
		}
		for _, candidates := range [][]string{nil, {"fin-1", "fin-2"}} {
			ids := w.readableDocuments(model, candidates)
			if slices.Contains(ids, "fin-1") || slices.Contains(ids, "fin-2") {
				t.Errorf("protected hits returned to %s: %v", p.EmployeeID, ids)
			}
		}
	}
	native := WithIdentity(context.Background(), "native-owner", company)
	if w.readable(native, ResourceKindDocument, "fin-1") || slices.Contains(w.listedDatasets(native), "ds-finance") || !w.readable(native, ResourceKindDocument, "sales-1") {
		t.Fatal("native ownership cannot substitute for employee membership")
	}
	member := eve
	member.Tags = append(slices.Clone(member.Tags), "g:"+requiredGroup)
	ctx := WithModelProvider(as("eve", member), "deepseek")
	if !w.readable(ctx, ResourceKindDataset, "ds-finance") || !w.readable(ctx, ResourceKindDocument, "fin-1") ||
		w.readable(ctx, ResourceKindDocument, "fin-2") || !slices.Equal(w.readableDocuments(ctx, nil), []string{"fin-1"}) {
		t.Fatal("group + inherited grant must permit fin-1, preserving the narrower fin-2 override")
	}
	if ids, err := ModelDatasetIDs(ctx, w.db); err != nil || !slices.Equal(ids, []string{"ds-finance"}) {
		t.Fatalf("member discovery: %v, %v", ids, err)
	}
	if got := w.readableDocuments(WithModelProvider(ctx, "openai"), nil); len(got) != 0 {
		t.Fatalf("model restriction was lost: %v", got)
	}
	if got := w.readableDocuments(as("eve", eve), []string{"fin-1"}); len(got) != 0 {
		t.Fatal("previously visible citation survived removal")
	}
	if got := w.readableDocuments(as("alice", alice), nil); !slices.Equal(got, []string{"sales-1"}) {
		t.Fatalf("normal dataset changed: %v", got)
	}
}

func TestRequiredGroupMissingOrMalformedFailsClosed(t *testing.T) {
	w := newGrantWorld(t)
	for _, value := range []string{"", "invalid", "00000000-0000-0000-0000-000000000000"} {
		if err := w.db.Exec("UPDATE knowledgebase SET required_group_id = ? WHERE id = ?", value, "ds-finance").Error; err != nil {
			t.Fatal(err)
		}
		p := boss
		p.Tags = []string{"g:" + value}
		ctx := as("boss", p)
		if w.readable(ctx, ResourceKindDocument, "fin-1") || slices.Contains(w.listedDatasets(ctx), "ds-finance") {
			t.Fatal("invalid group enabled access")
		}
	}
}

func TestRequiredGroupAlsoProtectsMultiplyLinkedFiles(t *testing.T) {
	w := newGrantWorld(t)
	requireFinanceGroup(t, w)
	if err := w.db.AutoMigrate(&entity.File{}, &entity.File2Document{}); err != nil {
		t.Fatal(err)
	}
	for _, row := range []any{
		&entity.File{ID: "raw", ParentID: "root", TenantID: company, CreatedBy: "native-owner", Name: "shared.pdf", Type: "pdf"},
		&entity.File2Document{ID: "a", FileID: ptr("raw"), DocumentID: ptr("sales-1")},
		&entity.File2Document{ID: "b", FileID: ptr("raw"), DocumentID: ptr("fin-1")},
	} {
		if err := w.db.Create(row).Error; err != nil {
			t.Fatal(err)
		}
	}
	if w.readable(as("boss", boss), ResourceKindFile, "raw") || w.readable(WithIdentity(context.Background(), "native-owner", company), ResourceKindFile, "raw") {
		t.Fatal("second dataset link bypassed the mandatory group")
	}
	for _, p := range []Principals{alice, boss} {
		ctx := as(p.EmployeeID, p)
		if w.readable(ctx, ResourceKindDocument, "sales-1") || len(w.readableDocuments(ctx, []string{"sales-1"})) != 0 {
			t.Fatal("ordinary dataset exposed the same protected source document")
		}
	}
	member := boss
	member.Tags = []string{"g:" + requiredGroup}
	if !w.readable(as("boss", member), ResourceKindFile, "raw") {
		t.Fatal("member manager should retain raw file access")
	}
}

func TestSoleOverridingGrantCannotExposeDatasetThroughGuardedSource(t *testing.T) {
	w := newGrantWorld(t)
	requireFinanceGroup(t, w)
	if err := w.db.Create(&entity.ResourceGrant{ID: "special", ResourceKind: entity.GrantResourceDocument, ResourceID: "sales-2", PrincipalTag: "u:eve"}).Error; err != nil {
		t.Fatal(err)
	}
	ctx := as("eve", eve)
	check := func(want bool) {
		t.Helper()
		if w.readable(ctx, ResourceKindDataset, "ds-sales") != want || slices.Contains(w.listedDatasets(ctx), "ds-sales") != want {
			t.Fatalf("dataset visibility via override should be %v", want)
		}
	}
	check(true)
	for _, doc := range []string{"sales-2", "fin-1"} {
		if err := w.db.Create(&entity.File2Document{ID: "link-" + doc, FileID: ptr("same-source"), DocumentID: ptr(doc)}).Error; err != nil {
			t.Fatal(err)
		}
	}
	check(false)
	member := eve
	member.Tags = append(slices.Clone(eve.Tags), "g:"+requiredGroup)
	ctx = as("eve", member)
	check(true)
}
