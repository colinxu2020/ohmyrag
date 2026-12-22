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

package permission

import (
	"context"
	"slices"
	"testing"

	"ragflow/internal/entity"
)

func toModel(ctx context.Context, provider string) context.Context {
	return WithModelProvider(ctx, provider)
}

// Passages for a model only come from documents that allow that model:
// ds-sales allows deepseek (default), ds-finance is changed to "openai,deepseek",
// fin-2 overrides with no providers (shown to employees, never to a model).
func TestModelBoundReadsHonourAllowedProviders(t *testing.T) {
	w := newGrantWorld(t)
	if err := w.db.Model(&entity.Knowledgebase{}).Where("id = ?", "ds-finance").
		Update("allowed_providers", "openai,deepseek").Error; err != nil {
		t.Fatal(err)
	}

	alice := as("alice", alice)
	if got := w.readableDocuments(alice, nil); !slices.Equal(got, []string{"fin-2", "sales-1"}) {
		t.Fatalf("for display alice reads %v", got)
	}
	if got := w.readableDocuments(toModel(alice, "deepseek"), nil); !slices.Equal(got, []string{"sales-1"}) {
		t.Errorf("to deepseek alice gets %v, want only sales-1 (fin-2 allows no model)", got)
	}
	if got := w.readableDocuments(toModel(alice, "openai"), nil); len(got) != 0 {
		t.Errorf("to openai alice gets %v, want nothing (ds-sales allows deepseek only)", got)
	}
	if w.readable(toModel(alice, "deepseek"), ResourceKindDocument, "fin-2") {
		t.Error("CheckResource must agree with the scope: fin-2 never goes to a model")
	}

	// A manager with a grant is bound by the providers too; list matching handles every position.
	if err := w.db.Create(&entity.ResourceGrant{ID: "g-fin", ResourceKind: entity.GrantResourceDataset,
		ResourceID: "ds-finance", PrincipalTag: "d:dept-fin"}).Error; err != nil {
		t.Fatal(err)
	}
	bob := as("bob", bob)
	for _, provider := range []string{"deepseek", "openai"} {
		if got := w.readableDocuments(toModel(bob, provider), nil); !slices.Equal(got, []string{"fin-1"}) {
			t.Errorf("to %s bob gets %v, want fin-1 only", provider, got)
		}
	}
	for _, provider := range []string{"", "kimi", "deep%", "deepseek,openai"} {
		if got := w.readableDocuments(toModel(bob, provider), nil); len(got) != 0 {
			t.Errorf("provider %q must match nothing, got %v", provider, got)
		}
	}

	// A document can open itself to a model on its own.
	providers := "deepseek"
	if err := w.db.Model(&entity.Document{}).Where("id = ?", "fin-2").
		Update("allowed_providers", &providers).Error; err != nil {
		t.Fatal(err)
	}
	if got := w.readableDocuments(toModel(alice, "deepseek"), nil); !slices.Equal(got, []string{"fin-2", "sales-1"}) {
		t.Errorf("after fin-2 allows deepseek alice gets %v", got)
	}
}

func TestProviderListMatching(t *testing.T) {
	for _, tc := range []struct {
		list, provider string
		want           bool
	}{
		{"deepseek", "deepseek", true}, {"openai,deepseek", "deepseek", true}, {"deepseek,openai", "openai", true},
		{" DeepSeek ", "deepseek", true}, {"", "deepseek", false}, {"deepseekx", "deepseek", false}, {"openai", "", false},
	} {
		if got := providerAllowed(tc.list, tc.provider); got != tc.want {
			t.Errorf("providerAllowed(%q, %q) = %v", tc.list, tc.provider, got)
		}
	}
}

func TestModelDatasetIDsExcludeDisplayOnlyDatasets(t *testing.T) {
	w := newGrantWorld(t)
	tests := []struct {
		ctx  context.Context
		want []string
	}{
		{toModel(as("alice", alice), "deepseek"), []string{"ds-sales"}},
		{toModel(as("alice", alice), "openai"), nil},
		{toModel(as("eve", eve), "deepseek"), nil},
		{toModel(as("boss", boss), "deepseek"), nil},
	}
	for _, tc := range tests {
		got, err := ModelDatasetIDs(tc.ctx, w.db)
		if err != nil || !slices.Equal(got, tc.want) {
			t.Fatalf("got %v, want %v (%v)", got, tc.want, err)
		}
	}
	if _, err := ModelDatasetIDs(as("alice", alice), w.db); err == nil {
		t.Fatal("unbound destination accepted")
	}
}

// Passages for a model follow the asker's own grants. Managing a dataset
// gives no extra reach there; the management paths keep it.
func TestModelBoundReadsIgnoreManagement(t *testing.T) {
	w := newGrantWorld(t)
	bob := as("bob", bob) // manages ds-finance, which has no dataset grants
	if got := w.readableDocuments(toModel(bob, "deepseek"), nil); len(got) != 0 {
		t.Errorf("to a model bob gets %v, want nothing without a grant", got)
	}
	if w.readable(toModel(bob, "deepseek"), ResourceKindDocument, "fin-1") {
		t.Error("CheckResource must agree: managing ds-finance does not open fin-1 to a model")
	}
	if got := w.readableDocuments(bob, nil); !slices.Equal(got, []string{"fin-1", "fin-2"}) {
		t.Errorf("for management bob reads %v, want fin-1 fin-2", got)
	}
	if w.readable(toModel(bob, "deepseek"), ResourceKindDataset, "ds-finance") {
		t.Error("to a model managing ds-finance does not make the dataset readable")
	}
	if !w.readable(bob, ResourceKindDataset, "ds-finance") {
		t.Error("for management bob reads ds-finance")
	}

	boss := as("boss", boss)
	if got := w.readableDocuments(toModel(boss, "deepseek"), nil); len(got) != 0 {
		t.Errorf("to a model the super admin gets %v, want nothing without a grant", got)
	}
	if got := w.readableDocuments(boss, nil); !slices.Equal(got, []string{"fin-1", "fin-2", "sales-1", "sales-2"}) {
		t.Errorf("for management the super admin reads %v", got)
	}
	if ids, err := ModelDatasetIDs(toModel(boss, "deepseek"), w.db); err != nil || len(ids) != 0 {
		t.Errorf("discovery for the super admin = %v, %v; want none", ids, err)
	}
	if w.readable(toModel(boss, "deepseek"), ResourceKindDataset, "ds-finance") {
		t.Error("to a model the super admin does not read ds-finance without a grant")
	}
	if !w.readable(boss, ResourceKindDataset, "ds-finance") {
		t.Error("for management the super admin reads ds-finance")
	}
	for _, id := range []string{"fin-1", "sales-1"} {
		if w.readable(toModel(boss, "deepseek"), ResourceKindDocument, id) {
			t.Errorf("to a model the super admin must not read %s without a grant", id)
		}
	}
}

// Dataset listings follow the same rule: with a model, management lists nothing.
func TestModelBoundDatasetListingsIgnoreManagement(t *testing.T) {
	w := newGrantWorld(t)
	bob, boss := as("bob", bob), as("boss", boss)
	if got := w.listedDatasets(toModel(bob, "deepseek")); len(got) != 0 {
		t.Errorf("to a model bob lists %v, want nothing without a grant", got)
	}
	if got := w.listedDatasets(toModel(boss, "deepseek")); len(got) != 0 {
		t.Errorf("to a model the super admin lists %v, want nothing without a grant", got)
	}
	if got := w.listedDatasets(bob); !slices.Equal(got, []string{"ds-finance"}) {
		t.Errorf("for management bob lists %v, want ds-finance", got)
	}
	if got := w.listedDatasets(boss); !slices.Equal(got, []string{"ds-finance", "ds-sales"}) {
		t.Errorf("for management the super admin lists %v, want both company datasets", got)
	}

	for _, g := range []*entity.ResourceGrant{
		{ID: "g-fin", ResourceKind: entity.GrantResourceDataset, ResourceID: "ds-finance", PrincipalTag: "d:dept-fin"},
		{ID: "g-boss", ResourceKind: entity.GrantResourceDataset, ResourceID: "ds-sales", PrincipalTag: "u:boss"},
	} {
		if err := w.db.Create(g).Error; err != nil {
			t.Fatal(err)
		}
	}
	if got := w.listedDatasets(toModel(bob, "deepseek")); !slices.Equal(got, []string{"ds-finance"}) {
		t.Errorf("to a model bob with a grant lists %v, want ds-finance", got)
	}
	if got := w.listedDatasets(toModel(boss, "deepseek")); !slices.Equal(got, []string{"ds-sales"}) {
		t.Errorf("to a model the super admin with a grant lists %v, want ds-sales", got)
	}
	if got := w.listedDatasets(bob); !slices.Equal(got, []string{"ds-finance"}) {
		t.Errorf("management listing for bob changed: %v", got)
	}
	if got := w.listedDatasets(boss); !slices.Equal(got, []string{"ds-finance", "ds-sales"}) {
		t.Errorf("management listing for the super admin changed: %v", got)
	}
}

func TestModelBoundManagersReadWhatIsGrantedToThem(t *testing.T) {
	w := newGrantWorld(t)
	for _, g := range []*entity.ResourceGrant{
		{ID: "g-fin", ResourceKind: entity.GrantResourceDataset, ResourceID: "ds-finance", PrincipalTag: "d:dept-fin"},
		{ID: "g-boss", ResourceKind: entity.GrantResourceDataset, ResourceID: "ds-sales", PrincipalTag: "u:boss"},
	} {
		if err := w.db.Create(g).Error; err != nil {
			t.Fatal(err)
		}
	}
	if got := w.readableDocuments(toModel(as("bob", bob), "deepseek"), nil); !slices.Equal(got, []string{"fin-1"}) {
		t.Errorf("bob with a department grant gets %v, want fin-1 (fin-2 overrides to alice only)", got)
	}
	if got := w.readableDocuments(toModel(as("boss", boss), "deepseek"), nil); !slices.Equal(got, []string{"sales-1"}) {
		t.Errorf("super admin with a personal grant gets %v, want sales-1 (sales-2 overrides with no grants)", got)
	}
}
