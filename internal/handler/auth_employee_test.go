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
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"

	"ragflow/internal/common"
	"ragflow/internal/entity"
	"ragflow/internal/permission"
	"ragflow/internal/phase1"
	"ragflow/internal/server/local"
	"ragflow/internal/service"
)

// employeeStub adds the optional employee-token resolver to the plain stub,
// whose access-token and API-token resolution always fail.
type employeeStub struct {
	stubUserTokenResolver
	resolveEmployeeFn func(ctx context.Context, authorization string) (*service.AuthIdentity, common.ErrorCode, error)
}

func (s *employeeStub) ResolveEmployeeToken(ctx context.Context, authorization string) (*service.AuthIdentity, common.ErrorCode, error) {
	return s.resolveEmployeeFn(ctx, authorization)
}

// serveWithAuth runs one request through AuthMiddleware and records the
// principals the handler sees.
func serveWithAuth(t *testing.T, resolver userTokenResolver) (*httptest.ResponseRecorder, *permission.Principals) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	local.InitAdminStatus()
	local.SetAdminStatus(local.Available, "unit test")
	var seen *permission.Principals
	engine := gin.New()
	engine.Use((&AuthHandler{userService: resolver}).AuthMiddleware())
	engine.GET("/probe", func(c *gin.Context) {
		if p, ok := permission.PrincipalsFromContext(c.Request.Context()); ok {
			seen = &p
		}
		c.Status(http.StatusNoContent)
	})
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/probe", nil)
	req.Header.Set("Authorization", "Bearer employee-token")
	engine.ServeHTTP(w, req)
	return w, seen
}

func TestAuthMiddlewareAcceptsEmployeeTokens(t *testing.T) {
	w, seen := serveWithAuth(t, &employeeStub{
		resolveEmployeeFn: func(_ context.Context, authorization string) (*service.AuthIdentity, common.ErrorCode, error) {
			if authorization != "Bearer employee-token" {
				t.Errorf("employee resolver got %q", authorization)
			}
			return &service.AuthIdentity{
				User:       &entity.User{ID: "shadow"},
				TenantID:   "company",
				Principals: &permission.Principals{EmployeeID: "e-1", Tags: []string{"u:e-1", "d:root"}},
			}, common.CodeSuccess, nil
		},
	})
	if w.Code != http.StatusNoContent {
		t.Fatalf("want 204, got %d (%s)", w.Code, w.Body.String())
	}
	if seen == nil || seen.EmployeeID != "e-1" || len(seen.Tags) != 2 {
		t.Fatalf("handler did not see the employee principals: %+v", seen)
	}
}

func TestAuthMiddlewareEmployeeFailures(t *testing.T) {
	invalid, _ := serveWithAuth(t, &employeeStub{
		resolveEmployeeFn: func(context.Context, string) (*service.AuthIdentity, common.ErrorCode, error) {
			return nil, common.CodeUnauthorized, phase1.ErrInvalidToken
		},
	})
	if invalid.Code != http.StatusUnauthorized {
		t.Fatalf("rejected employee token: want 401, got %d", invalid.Code)
	}
	outage, _ := serveWithAuth(t, &employeeStub{
		resolveEmployeeFn: func(context.Context, string) (*service.AuthIdentity, common.ErrorCode, error) {
			return nil, common.CodeServerError, phase1.ErrUnavailable
		},
	})
	if outage.Code != http.StatusServiceUnavailable {
		t.Fatalf("identity service down: want 503, got %d", outage.Code)
	}
	// Without the optional resolver (employee sign-in off) nothing changes.
	plain, seen := serveWithAuth(t, &stubUserTokenResolver{})
	if plain.Code != http.StatusUnauthorized || seen != nil {
		t.Fatalf("plain resolver: want 401 and no principals, got %d %+v", plain.Code, seen)
	}
}

func TestAPITokenCallersCarryNoPrincipals(t *testing.T) {
	w, seen := serveWithAuth(t, &stubUserTokenResolver{
		resolveAPITokenFn: func(context.Context, string) (*service.AuthIdentity, common.ErrorCode, error) {
			return &service.AuthIdentity{User: &entity.User{ID: "api-user"}, TenantID: "t"}, common.CodeSuccess, nil
		},
	})
	if seen != nil {
		t.Fatalf("API-token caller got employee principals: %+v (status %d)", seen, w.Code)
	}
}
