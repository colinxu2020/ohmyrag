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

//go:build !ee

package service

import (
	"context"
	"errors"
	"testing"

	"ragflow/internal/permission"
)

func TestDatasetWritesNeedAnAdminEmployee(t *testing.T) {
	plain := permission.WithPrincipals(context.Background(), permission.Principals{EmployeeID: "e", Tags: []string{"u:e"}})
	if err := CheckDatasetRole(plain, permission.ActionRead); err != nil {
		t.Fatalf("reading needs no admin role: %v", err)
	}
	if err := CheckDatasetRole(plain, permission.ActionWrite); !errors.Is(err, permission.ErrPermissionDenied) {
		t.Fatalf("an ordinary employee must not change datasets: %v", err)
	}
	for name, p := range map[string]permission.Principals{
		"department admin": {EmployeeID: "a", ManagedDepartmentIDs: []string{"d1"}},
		"super admin":      {EmployeeID: "s", SuperAdmin: true},
	} {
		if err := CheckDatasetRole(permission.WithPrincipals(context.Background(), p), permission.ActionWrite); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
	}
	if err := CheckDatasetRole(context.Background(), permission.ActionWrite); err != nil {
		t.Fatalf("ohmyrag's own users keep the community behavior: %v", err)
	}
}
