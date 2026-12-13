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

// Package phase1 talks to phase1-server, the company identity service. It turns
// an employee's session token into who the employee is: their ID, whether they
// are a super admin, the departments they administer, and the principal tags
// (u:<user>, g:<group>, d:<department and every ancestor>) that document grants
// are matched against. Nothing is cached: every call reflects the current state,
// so disabling an employee or changing their groups applies to the next request.
package phase1

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
)

var (
	// ErrInvalidToken means phase1-server does not accept the employee token:
	// unknown, expired, revoked, disabled employee, or initial password unchanged.
	ErrInvalidToken = errors.New("phase1: invalid employee token")
	// ErrUnavailable means the identity service could not answer (network error,
	// server error, or this service's own credentials are rejected).
	ErrUnavailable = errors.New("phase1: identity service unavailable")
)

// maxTokenLength mirrors phase1-server's limit on access_token.
const maxTokenLength = 256

// Employee is phase1-server's answer for a valid employee token.
type Employee struct {
	UserID               string   `json:"user_id"`
	Username             string   `json:"username"`
	DisplayName          string   `json:"display_name"`
	DepartmentID         string   `json:"department_id"`
	DeviceID             string   `json:"device_id"`
	IsSuperAdmin         bool     `json:"is_super_admin"`
	PrincipalTags        []string `json:"principal_tags"`
	ManagedDepartmentIDs []string `json:"managed_department_ids"`
}

// Client calls phase1-server's internal API with this service's own token
// (a service client holding the `authz` scope).
type Client struct {
	baseURL      string
	serviceToken string
	http         *http.Client
}

// NewClient returns a client for the phase1-server at baseURL.
func NewClient(baseURL, serviceToken string, timeout time.Duration) *Client {
	return &Client{
		baseURL:      strings.TrimRight(baseURL, "/"),
		serviceToken: serviceToken,
		http:         &http.Client{Timeout: timeout},
	}
}

// Introspect resolves an employee's session token.
func (c *Client) Introspect(ctx context.Context, accessToken string) (*Employee, error) {
	if accessToken == "" || len(accessToken) > maxTokenLength {
		return nil, ErrInvalidToken
	}
	body, err := json.Marshal(map[string]string{"access_token": accessToken})
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/internal/v1/authz/introspect", bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	req.Header.Set("Authorization", "Bearer "+c.serviceToken)
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	defer resp.Body.Close()
	payload, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrUnavailable, err)
	}

	switch {
	case resp.StatusCode == http.StatusOK:
		var employee Employee
		if err := json.Unmarshal(payload, &employee); err != nil {
			return nil, fmt.Errorf("%w: malformed introspect response: %v", ErrUnavailable, err)
		}
		if _, err := uuid.Parse(employee.UserID); err != nil {
			return nil, fmt.Errorf("%w: malformed user_id in introspect response", ErrUnavailable)
		}
		return &employee, nil
	case resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden ||
		resp.StatusCode == http.StatusUnprocessableEntity:
		// The same status codes also report problems with OUR service token;
		// those must surface as an outage, not as "this employee is unknown".
		if detail := errorDetail(payload); serviceCredentialProblem(detail) {
			return nil, fmt.Errorf("%w: service credentials rejected (%s)", ErrUnavailable, detail)
		}
		return nil, ErrInvalidToken
	default:
		return nil, fmt.Errorf("%w: HTTP %d", ErrUnavailable, resp.StatusCode)
	}
}

func errorDetail(payload []byte) string {
	var body struct {
		Detail any `json:"detail"`
	}
	if json.Unmarshal(payload, &body) != nil {
		return ""
	}
	detail, _ := body.Detail.(string)
	return detail
}

// serviceCredentialProblem reports phase1-server error codes about the calling
// service rather than about the employee token it forwarded.
func serviceCredentialProblem(detail string) bool {
	switch detail {
	case "authentication_required", "invalid_service_token", "scope_required":
		return true
	}
	return false
}

// ErrAdminRequired means the actor is no longer an active administrator.
var ErrAdminRequired = errors.New("phase1: admin required")

// ErrInvalidRequest means phase1-server rejected the input (e.g. a malformed ID).
var ErrInvalidRequest = errors.New("phase1: invalid request")

// Principal types, and the tag prefix each one uses.
const (
	PrincipalUser       = "user"
	PrincipalGroup      = "group"
	PrincipalDepartment = "department"
)

var tagPrefixes = map[string]string{PrincipalUser: "u", PrincipalGroup: "g", PrincipalDepartment: "d"}

// Tag returns the principal tag (u:/g:/d:<id>) grants are stored as, or "" for an unknown type.
func Tag(principalType, id string) string {
	prefix, ok := tagPrefixes[principalType]
	if !ok {
		return ""
	}
	return prefix + ":" + id
}

// ParseTag splits a principal tag back into its type and ID.
func ParseTag(tag string) (principalType, id string, ok bool) {
	prefix, id, found := strings.Cut(tag, ":")
	if !found || id == "" {
		return "", "", false
	}
	for principalType, p := range tagPrefixes {
		if p == prefix {
			return principalType, id, true
		}
	}
	return "", "", false
}

// PrincipalRef names a user, group or department.
type PrincipalRef struct {
	Type string `json:"type"`
	ID   string `json:"id"`
}

// Principal is a user, group or department as phase1-server describes it.
type Principal struct {
	Type   string `json:"type"`
	ID     string `json:"id"`
	Name   string `json:"name"`
	Detail string `json:"detail"`
	// OwnerDepartmentID is set for groups: the department whose admins manage it.
	OwnerDepartmentID *string `json:"owner_department_id"`
	Active            bool    `json:"active"`
}

// SearchPrincipals finds active users, groups and departments whose name contains q.
// principalType "" searches every type.
func (c *Client) SearchPrincipals(ctx context.Context, q, principalType string, limit int, actingUserID string) ([]Principal, error) {
	body := map[string]any{"q": q, "limit": limit, "acting_user_id": actingUserID}
	if principalType != "" {
		body["type"] = principalType
	}
	var out struct {
		Principals []Principal `json:"principals"`
	}
	if err := c.post(ctx, "/internal/v1/authz/principals/search", body, &out); err != nil {
		return nil, err
	}
	return out.Principals, nil
}

// ResolvePrincipals returns the given principals that exist, in input order.
func (c *Client) ResolvePrincipals(ctx context.Context, refs []PrincipalRef) ([]Principal, error) {
	if len(refs) == 0 {
		return nil, nil
	}
	var out struct {
		Principals []Principal `json:"principals"`
	}
	if err := c.post(ctx, "/internal/v1/authz/principals/resolve", map[string]any{"principals": refs}, &out); err != nil {
		return nil, err
	}
	return out.Principals, nil
}

// post sends a JSON request with this service's token and decodes a 200 answer.
func (c *Client) post(ctx context.Context, path string, in, out any) error {
	body, err := json.Marshal(in)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+path, bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	req.Header.Set("Authorization", "Bearer "+c.serviceToken)
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	defer resp.Body.Close()
	payload, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	switch resp.StatusCode {
	case http.StatusOK:
		if err := json.Unmarshal(payload, out); err != nil {
			return fmt.Errorf("%w: malformed response from %s: %v", ErrUnavailable, path, err)
		}
		return nil
	case http.StatusForbidden:
		if errorDetail(payload) == "admin_required" {
			return ErrAdminRequired
		}
		return ErrUnavailable
	case http.StatusUnprocessableEntity:
		return ErrInvalidRequest
	default:
		return fmt.Errorf("%w: %s answered HTTP %d (%s)", ErrUnavailable, path, resp.StatusCode, errorDetail(payload))
	}
}
