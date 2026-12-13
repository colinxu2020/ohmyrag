package router

import (
	"github.com/gin-gonic/gin"
	"net/http"
	"net/http/httptest"
	"ragflow/internal/permission"
	"testing"
)

func TestCompanyRoutesAreExplicit(t *testing.T) {
	for _, tc := range []struct {
		method, pattern, path string
		management, agent     bool
	}{
		{"POST", "/api/v1/mcp", "/api/v1/mcp", true, true},
		{"GET", "/api/v1/acl/resources", "/api/v1/acl/resources", true, false},
		{"POST", "/api/v1/datasets/:dataset_id/documents/parse", "/api/v1/datasets/ds/documents/parse", true, false},
		{"PUT", "/api/v1/documents/:id/acl", "/api/v1/documents/doc/acl", true, false},
		{"GET", "/api/v1/datasets/:dataset_id/ingestions", "/api/v1/datasets/ds/ingestions", false, false},
		{"POST", "/api/v1/retrieval", "/api/v1/retrieval", false, false},
		{"GET", "/api/v1/future", "/api/v1/future", false, false},
		{"POST", "/api/v1/system/tokens", "/api/v1/system/tokens", false, false},
	} {
		for _, caller := range []string{"native", "admin", "reader"} {
			r := gin.New()
			r.Use(employeeAccess)
			r.Handle(tc.method, tc.pattern, func(c *gin.Context) { c.Status(http.StatusNoContent) })
			req := httptest.NewRequest(tc.method, tc.path, nil)
			if caller != "native" {
				p := permission.Principals{EmployeeID: "e", SuperAdmin: caller == "admin"}
				req = req.WithContext(permission.WithPrincipals(req.Context(), p))
			}
			w := httptest.NewRecorder()
			r.ServeHTTP(w, req)
			want := http.StatusForbidden
			if caller == "native" || tc.agent || caller == "admin" && tc.management {
				want = http.StatusNoContent
			}
			if w.Code != want {
				t.Errorf("%s %s got %d, want %d", caller, tc.pattern, w.Code, want)
			}
		}
	}
}
