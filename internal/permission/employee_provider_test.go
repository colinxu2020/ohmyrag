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

	// Managers are bound by the providers too; list matching handles every position.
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
		{toModel(as("boss", boss), "deepseek"), []string{"ds-finance", "ds-sales"}},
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
