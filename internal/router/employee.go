package router

import (
	"github.com/gin-gonic/gin"
	"net/http"
	"ragflow/internal/common"
	"ragflow/internal/permission"
)

// Ordinary employees have one read-only agent surface. Do not give a new
// upstream route to company identities just because it has authentication.
// Management actions still check the ownership of each affected dataset.
func employeeAccess(c *gin.Context) {
	p, employee := permission.PrincipalsFromContext(c.Request.Context())
	if !employee {
		return
	}
	route := c.Request.Method + " " + c.FullPath()
	if route == "POST /api/v1/mcp" {
		return
	}
	if p.SuperAdmin || len(p.ManagedDepartmentIDs) > 0 {
		switch route {
		case "GET /api/v1/acl/resources", "GET /api/v1/acl/principals",
			"GET /api/v1/acl/audit/retrievals", "GET /api/v1/acl/audit/grants",
			"GET /api/v1/datasets/:dataset_id/acl", "PUT /api/v1/datasets/:dataset_id/acl",
			"GET /api/v1/documents/:id/acl", "PUT /api/v1/documents/:id/acl",
			"POST /api/v1/datasets", "POST /api/v1/datasets/:dataset_id/documents",
			"POST /api/v1/datasets/:dataset_id/documents/parse",
			"POST /api/v1/datasets/:dataset_id/documents/batch-update-status":
			return
		}
	}
	common.Respond(c, http.StatusForbidden, common.CodeForbidden, nil, "Operation unavailable for this account")
	c.Abort()
}
