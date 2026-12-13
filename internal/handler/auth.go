//
//  Copyright 2026 The InfiniFlow Authors. All Rights Reserved.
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
	"errors"
	"fmt"
	"net/http"
	"ragflow/internal/common"
	"ragflow/internal/entity"
	"ragflow/internal/permission"
	"ragflow/internal/phase1"
	"ragflow/internal/server/local"
	"ragflow/internal/service"
	"ragflow/internal/service/billing"

	"github.com/gin-gonic/gin"
)

// AuthHandler auth handler
type AuthHandler struct {
	userService userTokenResolver
}

// ResolveMCPUser applies the same API-key and user-token resolution used by
// the public MCP route, for the standalone native MCP transport. Beta tokens
// are rejected: they are embedded in share links and must not grant the full
// identity that MCP tools act with.
func (h *AuthHandler) ResolveMCPUser(ctx context.Context, authorization string) (*entity.User, error) {
	identity, err := h.ResolveMCPIdentity(ctx, authorization)
	if err != nil {
		return nil, err
	}
	return identity.User, nil
}

// ResolveMCPIdentity is ResolveMCPUser returning the whole identity, so company
// employees (phase1-server tokens, tried last) keep their principals.
func (h *AuthHandler) ResolveMCPIdentity(ctx context.Context, authorization string) (*service.AuthIdentity, error) {
	if authorization == "" {
		return nil, fmt.Errorf("missing authorization header")
	}
	if identity, code, err := h.userService.ResolveAccessToken(ctx, authorization); err == nil && code == common.CodeSuccess {
		return identity, nil
	}
	if identity, code, err := h.userService.ResolveAPIToken(ctx, authorization); err == nil && code == common.CodeSuccess {
		if allowed, err := billing.Get().APIAuthAllowed(ctx, identity.TenantID); !allowed {
			if err == nil {
				err = errors.New("access is not allowed")
			}
			return nil, err
		}
		return identity, nil
	}
	if identity, err := h.resolveEmployee(ctx, authorization); err == nil {
		return identity, nil
	} else if errors.Is(err, phase1.ErrUnavailable) {
		return nil, err
	}
	return nil, fmt.Errorf("invalid authorization")
}

// withAuthIdentity attaches an identity to ctx the way AuthMiddleware does for HTTP requests.
func withAuthIdentity(ctx context.Context, identity *service.AuthIdentity) context.Context {
	ctx = permission.WithIdentity(ctx, identity.User.ID, identity.TenantID)
	if identity.Principals != nil {
		ctx = permission.WithPrincipals(ctx, *identity.Principals)
	}
	return ctx
}

// userTokenResolver is the subset of UserService the auth
// middleware actually depends on. We keep it as a small interface
// so the test suite can swap in a stub without spinning up the
// full UserService (which requires a live Redis + token signing key).
type userTokenResolver interface {
	ResolveAccessToken(ctx context.Context, authorization string) (*service.AuthIdentity, common.ErrorCode, error)
	ResolveAPIToken(ctx context.Context, token string) (*service.AuthIdentity, common.ErrorCode, error)
}

// employeeTokenResolver is implemented by UserService when ohmyrag accepts
// phase1-server employee tokens. It is optional so test stubs need not provide it.
type employeeTokenResolver interface {
	ResolveEmployeeToken(ctx context.Context, authorization string) (*service.AuthIdentity, common.ErrorCode, error)
}

// resolveEmployee tries the employee token last, after ohmyrag's own tokens.
func (h *AuthHandler) resolveEmployee(ctx context.Context, authorization string) (*service.AuthIdentity, error) {
	resolver, ok := h.userService.(employeeTokenResolver)
	if !ok {
		return nil, service.ErrEmployeeAuthDisabled
	}
	identity, _, err := resolver.ResolveEmployeeToken(ctx, authorization)
	return identity, err
}

// NewAuthHandler create auth handler
func NewAuthHandler() *AuthHandler {
	return &AuthHandler{
		userService: service.NewUserService(),
	}
}

// using the tenant API surface.
func (h *AuthHandler) AuthMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		ctx := c.Request.Context()
		token := c.GetHeader("Authorization")
		if token == "" {
			common.Respond(c, http.StatusUnauthorized, 401, nil, "Missing Authorization header")
			c.Abort()
			return
		}

		authViaAPIToken := false

		identity, code, err := h.userService.ResolveAccessToken(ctx, token)
		if err != nil {
			identity, code, err = h.userService.ResolveAPIToken(ctx, token)
			if err == nil {
				authViaAPIToken = true
			} else if employee, employeeErr := h.resolveEmployee(ctx, token); employeeErr == nil {
				identity, err = employee, nil
			} else if errors.Is(employeeErr, phase1.ErrUnavailable) {
				// Do not report an identity-service outage as a bad token.
				common.Error("employee sign-in unavailable", employeeErr)
				common.Respond(c, http.StatusServiceUnavailable, common.CodeServerError, nil, "Identity service unavailable")
				c.Abort()
				return
			}
			if err != nil {
				common.Respond(c, http.StatusUnauthorized, code, nil, "Invalid access token")
				c.Abort()
				return
			}
		}

		if authViaAPIToken {
			if allowed, err := billing.Get().APIAuthAllowed(ctx, identity.TenantID); !allowed {
				if err == nil {
					err = errors.New("access is not allowed")
				}
				common.Respond(c, http.StatusForbidden, common.CodeForbidden, nil, err.Error())
				c.Abort()
				return
			}
		}

		if identity.User.IsSuperuser != nil && *identity.User.IsSuperuser {
			common.Respond(c, http.StatusForbidden, common.CodeForbidden, nil, "Super user shouldn't access the URL")
			c.Abort()
			return
		}

		if !local.IsAdminAvailable() {
			adminStatus := local.GetAdminStatus()
			errMsg := fmt.Sprintf("server error: %s", adminStatus.Reason)
			common.Warn(errMsg)
			common.Respond(c, http.StatusServiceUnavailable, common.CodeUnauthorized, nil, errMsg)
			c.Abort()
			return
		}

		setAuthIdentity(c, identity)
		c.Set("email", identity.User.Email)
		c.Set("auth_via_api_token", authViaAPIToken)
		c.Next()
	}
}

func setAuthIdentity(c *gin.Context, identity *service.AuthIdentity) {
	c.Set("user", identity.User)
	c.Set("user_id", identity.User.ID)
	c.Set("tenant_id", identity.TenantID)
	if identity.Principals != nil {
		c.Set("employee_id", identity.Principals.EmployeeID)
	}
	c.Request = c.Request.WithContext(withAuthIdentity(c.Request.Context(), identity))
}
