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
	stderrors "errors"
	"fmt"
	"slices"
	"strings"
	"sync"

	"gorm.io/gorm"

	"ragflow/internal/common"
	"ragflow/internal/dao"
	"ragflow/internal/entity"
	"ragflow/internal/permission"
	"ragflow/internal/phase1"
	"ragflow/internal/server"
)

// EmployeeLoginChannel marks the shadow users created for phase1-server
// employees. They have no password and cannot sign in any other way.
const EmployeeLoginChannel = "phase1"

// ErrEmployeeAuthDisabled means phase1-server sign-in is not configured.
var ErrEmployeeAuthDisabled = stderrors.New("employee sign-in is not configured")

// errNotEmployeeUser means an ohmyrag user that is not an employee shadow user
// already holds the ID an employee maps to.
var errNotEmployeeUser = stderrors.New("user id is held by a non-employee account")

// errEmployeeUserDisabled means an ohmyrag operator disabled the employee's
// shadow user: ohmyrag refuses it even while phase1-server still accepts the employee.
var errEmployeeUserDisabled = stderrors.New("employee account is disabled in ohmyrag")

// employeeIntrospector is the phase1-server API ohmyrag uses: introspect for
// sign-in, principal search and resolve for managing grants.
type employeeIntrospector interface {
	Introspect(ctx context.Context, accessToken string) (*phase1.Employee, error)
	SearchPrincipals(ctx context.Context, q, principalType string, limit int, actingUserID string) ([]phase1.Principal, error)
	ResolvePrincipals(ctx context.Context, refs []phase1.PrincipalRef) ([]phase1.Principal, error)
}

var (
	employeeDirectoryOnce   sync.Once
	employeeDirectoryClient employeeIntrospector
	employeeDirectoryTenant string
)

// employeeDirectory returns the phase1-server client and the company tenant,
// or nil when employee sign-in is not configured. Tests replace it.
var employeeDirectory = func() (employeeIntrospector, string) {
	employeeDirectoryOnce.Do(func() {
		cfg := server.GetConfig().GetPhase1Config()
		if cfg.Enabled() {
			employeeDirectoryClient = phase1.NewClient(cfg.URL, cfg.ServiceToken, cfg.Timeout)
			employeeDirectoryTenant = cfg.TenantID
		}
	})
	return employeeDirectoryClient, employeeDirectoryTenant
}

// ResolveEmployeeToken authenticates a phase1-server employee token. Every call
// asks phase1-server (no cache), so a disabled employee is refused on the next
// request. The employee acts as a shadow ohmyrag user in the company tenant,
// and the returned identity carries the employee's principals for document grants.
//
// Errors: phase1.ErrInvalidToken (with CodeUnauthorized) when phase1-server does
// not accept the token; phase1.ErrUnavailable (with CodeServerError) when it
// cannot answer; ErrEmployeeAuthDisabled when it is not configured.
func (s *UserService) ResolveEmployeeToken(ctx context.Context, authorization string) (*AuthIdentity, common.ErrorCode, error) {
	directory, tenantID := employeeDirectory()
	if directory == nil {
		return nil, common.CodeUnauthorized, ErrEmployeeAuthDisabled
	}
	employee, err := directory.Introspect(ctx, bearerToken(authorization))
	if err != nil {
		if stderrors.Is(err, phase1.ErrInvalidToken) {
			return nil, common.CodeUnauthorized, err
		}
		return nil, common.CodeServerError, err
	}
	user, err := ensureEmployeeUser(ctx, dao.DB, employee, tenantID)
	if err != nil {
		if stderrors.Is(err, errNotEmployeeUser) || stderrors.Is(err, errEmployeeUserDisabled) {
			return nil, common.CodeUnauthorized, err
		}
		return nil, common.CodeServerError, err
	}
	return &AuthIdentity{
		User:     user,
		TenantID: tenantID,
		recheck: func(checkCtx context.Context) error {
			current, err := directory.Introspect(checkCtx, bearerToken(authorization))
			if err != nil {
				return err
			}
			if current.UserID != employee.UserID || current.DeviceID != employee.DeviceID ||
				current.IsSuperAdmin != employee.IsSuperAdmin ||
				!slices.Equal(current.PrincipalTags, employee.PrincipalTags) ||
				!slices.Equal(current.ManagedDepartmentIDs, employee.ManagedDepartmentIDs) {
				return permission.ErrPermissionDenied
			}
			return nil
		},
		Principals: &permission.Principals{
			EmployeeID:           employee.UserID,
			Tags:                 employee.PrincipalTags,
			SuperAdmin:           employee.IsSuperAdmin,
			ManagedDepartmentIDs: employee.ManagedDepartmentIDs,
		},
	}, common.CodeSuccess, nil
}

// bearerToken strips an optional "Bearer " prefix.
func bearerToken(authorization string) string {
	token := strings.TrimSpace(authorization)
	if len(token) > 7 && strings.EqualFold(token[:7], "bearer ") {
		token = strings.TrimSpace(token[7:])
	}
	return token
}

// EmployeeUserID is the ohmyrag user ID of an employee's shadow user: the
// phase1-server user UUID without dashes, so the mapping needs no extra column.
func EmployeeUserID(employeeID string) string {
	return strings.ToLower(strings.ReplaceAll(employeeID, "-", ""))
}

// ensureEmployeeUser returns the employee's shadow user, creating it and its
// company-tenant membership on first sight, and keeps the display name current.
func ensureEmployeeUser(ctx context.Context, db *gorm.DB, employee *phase1.Employee, tenantID string) (*entity.User, error) {
	userID := EmployeeUserID(employee.UserID)
	nickname := strings.TrimSpace(employee.DisplayName)
	if nickname == "" {
		nickname = employee.Username
	}

	var user entity.User
	err := db.WithContext(ctx).Take(&user, "id = ?", userID).Error
	if stderrors.Is(err, gorm.ErrRecordNotFound) {
		user, err = createEmployeeUser(ctx, db, userID, nickname, tenantID)
	}
	if err != nil {
		return nil, err
	}
	if user.LoginChannel == nil || *user.LoginChannel != EmployeeLoginChannel {
		return nil, errNotEmployeeUser
	}
	if user.IsActive != "1" || (user.Status != nil && *user.Status != string(entity.StatusValid)) {
		return nil, errEmployeeUserDisabled
	}
	if user.Nickname != nickname {
		if err := db.WithContext(ctx).Model(&entity.User{}).Where("id = ?", userID).
			Update("nickname", nickname).Error; err != nil {
			return nil, fmt.Errorf("update employee nickname: %w", err)
		}
		user.Nickname = nickname
	}
	if err := ensureEmployeeMembership(ctx, db, userID, tenantID); err != nil {
		return nil, err
	}
	return &user, nil
}

func createEmployeeUser(ctx context.Context, db *gorm.DB, userID, nickname, tenantID string) (entity.User, error) {
	channel := EmployeeLoginChannel
	active := string(entity.StatusValid)
	superuser := false
	user := entity.User{
		ID:              userID,
		Nickname:        nickname,
		Email:           userID + "@phase1.invalid",
		LoginChannel:    &channel,
		IsAuthenticated: "1",
		IsActive:        "1",
		IsAnonymous:     "0",
		Status:          &active,
		IsSuperuser:     &superuser,
	}
	err := db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(&user).Error; err != nil {
			return err
		}
		return createEmployeeMembership(tx, userID, tenantID)
	})
	if err == nil {
		return user, nil
	}
	// Two first requests may race: keep whichever row won.
	var existing entity.User
	if readErr := db.WithContext(ctx).Take(&existing, "id = ?", userID).Error; readErr == nil {
		return existing, nil
	}
	return entity.User{}, fmt.Errorf("create employee user: %w", err)
}

func ensureEmployeeMembership(ctx context.Context, db *gorm.DB, userID, tenantID string) error {
	var count int64
	if err := db.WithContext(ctx).Model(&entity.UserTenant{}).
		Where("user_id = ? AND tenant_id = ?", userID, tenantID).Count(&count).Error; err != nil {
		return fmt.Errorf("check employee membership: %w", err)
	}
	if count > 0 {
		return nil
	}
	if err := createEmployeeMembership(db.WithContext(ctx), userID, tenantID); err != nil {
		// A concurrent request may have created it.
		if db.WithContext(ctx).Model(&entity.UserTenant{}).
			Where("user_id = ? AND tenant_id = ?", userID, tenantID).Count(&count).Error == nil && count > 0 {
			return nil
		}
		return fmt.Errorf("create employee membership: %w", err)
	}
	return nil
}

func createEmployeeMembership(tx *gorm.DB, userID, tenantID string) error {
	status := string(entity.StatusValid)
	return tx.Create(&entity.UserTenant{
		ID:       common.GenerateToken(),
		UserID:   userID,
		TenantID: tenantID,
		Role:     string(permission.RoleNormal),
		Status:   &status,
	}).Error
}

type employeeRecheckKey struct{}

// Context keeps the company employee's authorization bound to this request.
// Only the identity service knows how to repeat the check.
func (a *AuthIdentity) Context(ctx context.Context) context.Context {
	ctx = permission.WithIdentity(ctx, a.User.ID, a.TenantID)
	if a.Principals != nil {
		ctx = permission.WithPrincipals(ctx, *a.Principals)
		if a.recheck != nil {
			ctx = context.WithValue(ctx, employeeRecheckKey{}, a.recheck)
		}
	}
	return ctx
}

// RecheckEmployee fails closed when a tool is missing its original session.
// Never perform this network call while holding a database transaction.
func RecheckEmployee(ctx context.Context) error {
	check, ok := ctx.Value(employeeRecheckKey{}).(func(context.Context) error)
	if !ok {
		return permission.ErrUnauthenticated
	}
	return check(ctx)
}
