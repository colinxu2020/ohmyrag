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

import "context"

type principalsContextKey struct{}

// Principals is an employee's identity as the company identity service
// (phase1-server) reports it for the current request. Document grants name
// users, groups and departments; a grant applies when its tag is one of Tags.
type Principals struct {
	// EmployeeID is the phase1-server user ID (a UUID with dashes).
	EmployeeID string
	// Tags are u:<user>, g:<group> and d:<department> for the employee's
	// department and every ancestor of it.
	Tags []string
	// SuperAdmin may manage datasets subject to mandatory group membership.
	SuperAdmin bool
	// ManagedDepartmentIDs are the departments under the employee's admin
	// scopes, subtrees included. Empty for non-admins.
	ManagedDepartmentIDs []string
}

// WithPrincipals attaches the employee's principals to a request context.
func WithPrincipals(ctx context.Context, principals Principals) context.Context {
	return context.WithValue(ctx, principalsContextKey{}, principals)
}

// PrincipalsFromContext returns the employee principals attached to ctx, and
// false for callers that did not authenticate as an employee (for example
// with an ohmyrag API token).
func PrincipalsFromContext(ctx context.Context) (Principals, bool) {
	if ctx == nil {
		return Principals{}, false
	}
	principals, ok := ctx.Value(principalsContextKey{}).(Principals)
	return principals, ok
}

type modelProviderContextKey struct{}

// WithModelProvider marks the request as retrieving passages that will be sent
// to the given cloud model (e.g. "deepseek"). For employees, documents whose
// allowed providers do not include it are then not readable at all.
func WithModelProvider(ctx context.Context, provider string) context.Context {
	return context.WithValue(ctx, modelProviderContextKey{}, provider)
}

// ModelProviderFromContext returns the cloud model the request's passages go
// to, and false when they are only shown to the employee.
func ModelProviderFromContext(ctx context.Context) (string, bool) {
	if ctx == nil {
		return "", false
	}
	provider, ok := ctx.Value(modelProviderContextKey{}).(string)
	return provider, ok
}
