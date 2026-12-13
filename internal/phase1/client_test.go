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

package phase1

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

const employeeID = "0b6f2c1e-6a51-4f0e-9a39-6c1f4e0d2a77"

// fakePhase1 answers introspect like phase1-server: the service token must be
// "svc", and only the employee token "good" is valid.
func fakePhase1(t *testing.T, status int, body string) (*httptest.Server, *[]string) {
	t.Helper()
	var seen []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/internal/v1/authz/introspect" {
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
		}
		var in struct {
			AccessToken string `json:"access_token"`
		}
		_ = json.NewDecoder(r.Body).Decode(&in)
		seen = append(seen, r.Header.Get("Authorization")+"|"+in.AccessToken)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	return srv, &seen
}

func TestIntrospectReturnsTheEmployee(t *testing.T) {
	body := `{"user_id":"` + employeeID + `","username":"alice","display_name":"Alice","department_id":"d1",
		"device_id":"dev","is_super_admin":false,"principal_tags":["u:` + employeeID + `","d:root","d:east"],
		"managed_department_ids":["east"]}`
	srv, seen := fakePhase1(t, http.StatusOK, body)

	employee, err := NewClient(srv.URL+"/", "svc", time.Second).Introspect(context.Background(), "good")
	if err != nil {
		t.Fatalf("Introspect: %v", err)
	}
	if employee.UserID != employeeID || employee.DisplayName != "Alice" || len(employee.PrincipalTags) != 3 ||
		employee.ManagedDepartmentIDs[0] != "east" || employee.IsSuperAdmin {
		t.Fatalf("unexpected employee: %+v", employee)
	}
	if got := strings.Join(*seen, ","); got != "Bearer svc|good" {
		t.Fatalf("request sent %q, want service token and employee token", got)
	}
}

func TestIntrospectRejectedEmployeeIsAnInvalidToken(t *testing.T) {
	for _, tc := range []struct {
		status int
		body   string
	}{
		{http.StatusUnauthorized, `{"detail":"invalid_session"}`},
		{http.StatusForbidden, `{"detail":"password_change_required"}`},
		{http.StatusUnprocessableEntity, `{"detail":"invalid_request","fields":["access_token"]}`},
	} {
		srv, _ := fakePhase1(t, tc.status, tc.body)
		_, err := NewClient(srv.URL, "svc", time.Second).Introspect(context.Background(), "bad")
		if !errors.Is(err, ErrInvalidToken) {
			t.Fatalf("status %d %s: got %v, want ErrInvalidToken", tc.status, tc.body, err)
		}
	}
}

func TestIntrospectServiceProblemsAreAnOutage(t *testing.T) {
	for _, tc := range []struct {
		status int
		body   string
	}{
		{http.StatusUnauthorized, `{"detail":"invalid_service_token"}`},
		{http.StatusForbidden, `{"detail":"scope_required"}`},
		{http.StatusInternalServerError, `oops`},
		{http.StatusOK, `{"user_id":"not-a-uuid"}`},
	} {
		srv, _ := fakePhase1(t, tc.status, tc.body)
		_, err := NewClient(srv.URL, "svc", time.Second).Introspect(context.Background(), "good")
		if !errors.Is(err, ErrUnavailable) {
			t.Fatalf("status %d %s: got %v, want ErrUnavailable", tc.status, tc.body, err)
		}
	}

	_, err := NewClient("http://127.0.0.1:1", "svc", 200*time.Millisecond).Introspect(context.Background(), "good")
	if !errors.Is(err, ErrUnavailable) {
		t.Fatalf("unreachable server: got %v, want ErrUnavailable", err)
	}
}

func TestIntrospectNeverSendsEmptyOrOversizedTokens(t *testing.T) {
	srv, seen := fakePhase1(t, http.StatusOK, `{}`)
	client := NewClient(srv.URL, "svc", time.Second)
	for _, token := range []string{"", strings.Repeat("x", maxTokenLength+1)} {
		if _, err := client.Introspect(context.Background(), token); !errors.Is(err, ErrInvalidToken) {
			t.Fatalf("token of length %d: got %v, want ErrInvalidToken", len(token), err)
		}
	}
	if len(*seen) != 0 {
		t.Fatalf("phase1-server was called %d times, want 0", len(*seen))
	}
}

func TestPrincipalSearchAndResolve(t *testing.T) {
	var paths []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		paths = append(paths, r.URL.Path)
		if r.Header.Get("Authorization") != "Bearer svc" {
			t.Errorf("missing service token on %s", r.URL.Path)
		}
		var in map[string]any
		_ = json.NewDecoder(r.Body).Decode(&in)
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/internal/v1/authz/principals/search" && in["acting_user_id"] != "admin-1" {
			t.Error("missing acting employee")
		}
		if r.URL.Path == "/internal/v1/authz/principals/resolve" && in["principals"] == nil {
			w.WriteHeader(http.StatusUnprocessableEntity)
			return
		}
		_, _ = w.Write([]byte(`{"principals":[{"type":"group","id":"g1","name":"项目组","detail":"","owner_department_id":"d1","active":true}]}`))
	}))
	defer srv.Close()
	client := NewClient(srv.URL, "svc", time.Second)

	found, err := client.SearchPrincipals(context.Background(), "项目", PrincipalGroup, 10, "admin-1")
	if err != nil || len(found) != 1 || *found[0].OwnerDepartmentID != "d1" {
		t.Fatalf("search: %+v %v", found, err)
	}
	resolved, err := client.ResolvePrincipals(context.Background(), []PrincipalRef{{Type: PrincipalGroup, ID: "g1"}})
	if err != nil || len(resolved) != 1 || resolved[0].Name != "项目组" {
		t.Fatalf("resolve: %+v %v", resolved, err)
	}
	if got, err := client.ResolvePrincipals(context.Background(), nil); got != nil || err != nil {
		t.Fatalf("empty resolve must not call phase1-server: %v %v", got, err)
	}
	if len(paths) != 2 {
		t.Fatalf("calls %v", paths)
	}
}

func TestTags(t *testing.T) {
	if Tag(PrincipalDepartment, "x") != "d:x" || Tag("robot", "x") != "" {
		t.Fatal("Tag")
	}
	if typ, id, ok := ParseTag("g:abc"); !ok || typ != PrincipalGroup || id != "abc" {
		t.Fatal("ParseTag")
	}
	for _, bad := range []string{"x:abc", "g:", "nocolon"} {
		if _, _, ok := ParseTag(bad); ok {
			t.Fatalf("ParseTag(%q) accepted", bad)
		}
	}
}
