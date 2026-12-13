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

package handler

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"ragflow/internal/common"
	"ragflow/internal/entity"
	"ragflow/internal/permission"
	"ragflow/internal/service"
)

func TestEmployeeMCPRetrievalUsesTheConfiguredModel(t *testing.T) {
	orig := mcpKBProvider
	t.Cleanup(func() { mcpKBProvider = orig })

	native := permission.WithIdentity(context.Background(), "ops", "t")
	if ctx, err := withEmployeeModelProvider(native); err != nil {
		t.Fatalf("native user: %v", err)
	} else if _, toModel := permission.ModelProviderFromContext(ctx); toModel {
		t.Fatal("ohmyrag's own users are not model-restricted")
	}

	employee := permission.WithPrincipals(native, permission.Principals{EmployeeID: "e", Tags: []string{"u:e"}})
	mcpKBProvider = func() string { return "" }
	if _, err := withEmployeeModelProvider(employee); !errors.Is(err, errMCPProviderUnset) {
		t.Fatalf("unset provider must refuse employee retrieval, got %v", err)
	}
	mcpKBProvider = func() string { return "deepseek" }
	ctx, err := withEmployeeModelProvider(employee)
	if err != nil {
		t.Fatal(err)
	}
	if provider, _ := permission.ModelProviderFromContext(ctx); provider != "deepseek" {
		t.Fatalf("provider = %q", provider)
	}
}

func TestStandaloneMCPResolvesEmployeesWithPrincipals(t *testing.T) {
	auth := &AuthHandler{userService: &employeeStub{
		resolveEmployeeFn: func(_ context.Context, authorization string) (*service.AuthIdentity, common.ErrorCode, error) {
			if authorization != "Bearer emp" {
				return nil, common.CodeUnauthorized, errors.New("unknown")
			}
			return &service.AuthIdentity{User: &entity.User{ID: "shadow"}, TenantID: "company",
				Principals: &permission.Principals{EmployeeID: "e-1", Tags: []string{"u:e-1"}}}, common.CodeSuccess, nil
		},
	}}
	identity, err := auth.ResolveMCPIdentity(context.Background(), "Bearer emp")
	if err != nil {
		t.Fatal(err)
	}
	ctx := identity.Context(context.Background())
	principals, ok := permission.PrincipalsFromContext(ctx)
	if !ok || principals.EmployeeID != "e-1" || permission.UserIDFromContext(ctx) != "shadow" ||
		permission.TenantIDFromContext(ctx) != "company" {
		t.Fatalf("identity lost: principals=%+v ok=%v user=%q", principals, ok, permission.UserIDFromContext(ctx))
	}
	if _, err := auth.ResolveMCPIdentity(context.Background(), "Bearer nope"); err == nil {
		t.Fatal("an unknown token must be refused")
	}
}

func TestEmployeeResponseOnlyContainsPassageAndCitation(t *testing.T) {
	result, err := renderEmployeePassages([]map[string]any{
		{"document_id": "d", "id": "c", "document_keyword": "Title", "content": "Body", "location": "private", "meta_fields": "private", "dataset_id": "private", "thumbnail": "private"},
		{"id": "ignored", "content": "private"},
	})
	if err != nil || strings.Contains(result, "private") {
		t.Fatalf("response: %s %v", result, err)
	}
	var data struct{ Passages []employeePassage }
	if err = json.Unmarshal([]byte(result), &data); err != nil || len(data.Passages) != 1 || data.Passages[0] != (employeePassage{"d", "c", "Title", "Body"}) {
		t.Fatalf("passages: %s %v", result, err)
	}
}
