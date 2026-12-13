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

package mcp

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"

	"ragflow/internal/permission"
)

// A resolver must name a user; a context without one is refused before any tool runs.
func TestIdentityHandlerRefusesContextsWithoutAUser(t *testing.T) {
	for name, resolve := range map[string]func(context.Context, string) (context.Context, error){
		"nil context": func(context.Context, string) (context.Context, error) { return nil, nil },
		"no user":     func(ctx context.Context, _ string) (context.Context, error) { return ctx, nil },
		"tenant only": func(ctx context.Context, _ string) (context.Context, error) {
			return permission.WithTenantID(ctx, "t"), nil
		},
	} {
		t.Run(name, func(t *testing.T) {
			h := NewIdentityHandler(resolve, nil, Options{true, true, true})
			defer h.Close()
			r := httptest.NewRequest(http.MethodGet, "http://localhost/sse", nil)
			r = r.WithContext(context.WithValue(r.Context(), http.LocalAddrContextKey, &net.TCPAddr{IP: net.ParseIP("127.0.0.1"), Port: 9382}))
			w := httptest.NewRecorder()
			h.ServeHTTP(w, r)
			if w.Code != http.StatusUnauthorized {
				t.Fatalf("status = %d, want 401", w.Code)
			}
		})
	}
}
