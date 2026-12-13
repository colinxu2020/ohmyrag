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
	"errors"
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
	testEmployeeID = "0B6F2C1E-6A51-4F0E-9A39-6C1F4E0D2A77"
	companyTenant  = "company0000000000000000000000000"
)

type stubDirectory struct {
	employees map[string]*phase1.Employee
	err       error
	calls     int
}

func (s *stubDirectory) Introspect(_ context.Context, token string) (*phase1.Employee, error) {
	s.calls++
	if s.err != nil {
		return nil, s.err
	}
	employee, ok := s.employees[token]
	if !ok {
		return nil, phase1.ErrInvalidToken
	}
	copied := *employee
	return &copied, nil
}

func (s *stubDirectory) SearchPrincipals(context.Context, string, string, int, string) ([]phase1.Principal, error) {
	return nil, s.err
}

func (s *stubDirectory) ResolvePrincipals(context.Context, []phase1.PrincipalRef) ([]phase1.Principal, error) {
	return nil, s.err
}

func setupEmployeeAuth(t *testing.T, directory employeeIntrospector) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{Logger: testutil.NewDBLogger()})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	if err := db.AutoMigrate(&entity.User{}, &entity.UserTenant{}); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	origDB, origDirectory := dao.DB, employeeDirectory
	dao.DB = db
	employeeDirectory = func() (employeeIntrospector, string) { return directory, companyTenant }
	t.Cleanup(func() {
		dao.DB = origDB
		employeeDirectory = origDirectory
	})
	return db
}

func alice() *phase1.Employee {
	return &phase1.Employee{
		UserID: testEmployeeID, Username: "alice", DisplayName: "Alice",
		PrincipalTags:        []string{"u:" + testEmployeeID, "d:root", "d:east"},
		ManagedDepartmentIDs: []string{"east"},
	}
}

func TestEmployeeTokenCreatesShadowUserOnce(t *testing.T) {
	directory := &stubDirectory{employees: map[string]*phase1.Employee{"tok": alice()}}
	db := setupEmployeeAuth(t, directory)
	svc := &UserService{}

	identity, code, err := svc.ResolveEmployeeToken(context.Background(), "Bearer tok")
	if err != nil || code != common.CodeSuccess {
		t.Fatalf("ResolveEmployeeToken: code=%v err=%v", code, err)
	}
	wantID := "0b6f2c1e6a514f0e9a396c1f4e0d2a77"
	if identity.User.ID != wantID || identity.TenantID != companyTenant || identity.User.Nickname != "Alice" {
		t.Fatalf("unexpected identity: user=%+v tenant=%s", identity.User, identity.TenantID)
	}
	if identity.Principals == nil || identity.Principals.EmployeeID != testEmployeeID ||
		len(identity.Principals.Tags) != 3 || identity.Principals.ManagedDepartmentIDs[0] != "east" {
		t.Fatalf("unexpected principals: %+v", identity.Principals)
	}
	if identity.User.Password != nil || *identity.User.LoginChannel != EmployeeLoginChannel {
		t.Fatalf("shadow user must have no password and the phase1 channel: %+v", identity.User)
	}

	// Second request: same user, renamed in phase1-server, still one membership.
	directory.employees["tok"].DisplayName = "Alice Wang"
	again, _, err := svc.ResolveEmployeeToken(context.Background(), "tok")
	if err != nil || again.User.ID != wantID || again.User.Nickname != "Alice Wang" {
		t.Fatalf("second resolve: user=%+v err=%v", again.User, err)
	}
	var users, memberships int64
	db.Model(&entity.User{}).Count(&users)
	db.Model(&entity.UserTenant{}).Where("user_id = ? AND tenant_id = ? AND role = ?", wantID, companyTenant, "normal").
		Count(&memberships)
	if users != 1 || memberships != 1 {
		t.Fatalf("users=%d memberships=%d, want 1 and 1", users, memberships)
	}
	if directory.calls != 2 {
		t.Fatalf("phase1-server asked %d times, want once per request (no cache)", directory.calls)
	}
}

func TestEmployeeTokenErrors(t *testing.T) {
	directory := &stubDirectory{employees: map[string]*phase1.Employee{"tok": alice()}}
	setupEmployeeAuth(t, directory)
	svc := &UserService{}

	if _, code, err := svc.ResolveEmployeeToken(context.Background(), "nope"); !errors.Is(err, phase1.ErrInvalidToken) ||
		code != common.CodeUnauthorized {
		t.Fatalf("unknown token: code=%v err=%v", code, err)
	}
	directory.err = phase1.ErrUnavailable
	if _, code, err := svc.ResolveEmployeeToken(context.Background(), "tok"); !errors.Is(err, phase1.ErrUnavailable) ||
		code != common.CodeServerError {
		t.Fatalf("outage: code=%v err=%v", code, err)
	}

	employeeDirectory = func() (employeeIntrospector, string) { return nil, "" }
	if _, _, err := svc.ResolveEmployeeToken(context.Background(), "tok"); !errors.Is(err, ErrEmployeeAuthDisabled) {
		t.Fatalf("not configured: err=%v", err)
	}
}

func TestEmployeeCannotTakeOverANativeUser(t *testing.T) {
	directory := &stubDirectory{employees: map[string]*phase1.Employee{"tok": alice()}}
	db := setupEmployeeAuth(t, directory)
	native := entity.User{ID: EmployeeUserID(testEmployeeID), Nickname: "ops", Email: "ops@example.com",
		IsAuthenticated: "1", IsActive: "1", IsAnonymous: "0"}
	if err := db.Create(&native).Error; err != nil {
		t.Fatalf("seed native user: %v", err)
	}
	_, code, err := (&UserService{}).ResolveEmployeeToken(context.Background(), "tok")
	if !errors.Is(err, errNotEmployeeUser) || code != common.CodeUnauthorized {
		t.Fatalf("collision: code=%v err=%v", code, err)
	}
}

func TestDisabledShadowUserIsRefused(t *testing.T) {
	directory := &stubDirectory{employees: map[string]*phase1.Employee{"tok": alice()}}
	db := setupEmployeeAuth(t, directory)
	svc := &UserService{}
	if _, _, err := svc.ResolveEmployeeToken(context.Background(), "tok"); err != nil {
		t.Fatal(err)
	}
	for column, value := range map[string]string{"is_active": "0", "status": "0"} {
		db.Model(&entity.User{}).Where("id = ?", EmployeeUserID(testEmployeeID)).Updates(map[string]any{"is_active": "1", "status": "1"})
		db.Model(&entity.User{}).Where("id = ?", EmployeeUserID(testEmployeeID)).Update(column, value)
		if _, code, err := svc.ResolveEmployeeToken(context.Background(), "tok"); !errors.Is(err, errEmployeeUserDisabled) ||
			code != common.CodeUnauthorized {
			t.Fatalf("%s=%s: code=%v err=%v", column, value, code, err)
		}
	}
}

func TestEmployeeRequestDetectsMidFlightChanges(t *testing.T) {
	directory := &stubDirectory{employees: map[string]*phase1.Employee{"employee": alice()}}
	setupEmployeeAuth(t, directory)
	identity, _, err := NewUserService().ResolveEmployeeToken(t.Context(), "employee")
	if err != nil {
		t.Fatal(err)
	}
	ctx := identity.Context(t.Context())
	if err := RecheckEmployee(ctx); err != nil {
		t.Fatal(err)
	}
	directory.employees["employee"].PrincipalTags = []string{"u:changed"}
	if err := RecheckEmployee(ctx); !errors.Is(err, permission.ErrPermissionDenied) {
		t.Fatalf("changed group: %v", err)
	}
	delete(directory.employees, "employee")
	if err := RecheckEmployee(ctx); !errors.Is(err, phase1.ErrInvalidToken) {
		t.Fatalf("revoked session: %v", err)
	}
	if err := RecheckEmployee(t.Context()); !errors.Is(err, permission.ErrUnauthenticated) {
		t.Fatalf("missing identity: %v", err)
	}
}
