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

package handler

import (
	"context"
	"strconv"

	"github.com/gin-gonic/gin"

	"ragflow/internal/common"
	"ragflow/internal/service"
)

// aclService is the subset of service.ACLService the handler uses.
type aclService interface {
	GetDatasetACL(ctx context.Context, datasetID string) (*service.ACLView, common.ErrorCode, error)
	UpdateDatasetACL(ctx context.Context, datasetID string, req service.UpdateACLRequest) (*service.ACLView, common.ErrorCode, error)
	GetDocumentACL(ctx context.Context, documentID string) (*service.ACLView, common.ErrorCode, error)
	UpdateDocumentACL(ctx context.Context, documentID string, req service.UpdateACLRequest) (*service.ACLView, common.ErrorCode, error)
	SearchPrincipals(ctx context.Context, q, principalType string, limit int) ([]service.ACLPrincipal, common.ErrorCode, error)
}

// ACLHandler serves company document grants: who may read a dataset's
// documents or one document, and which cloud models passages may go to.
type ACLHandler struct {
	acl aclService
}

// NewACLHandler returns the grant management handler.
func NewACLHandler(acl *service.ACLService) *ACLHandler {
	return &ACLHandler{acl: acl}
}

func respondACL[T any](c *gin.Context, result T, code common.ErrorCode, err error) {
	if err != nil {
		if code == common.CodeServerError {
			common.Error("grant management failed", err)
			common.RespondError(c, code, "grant management unavailable")
			return
		}
		if refusal := service.RejectedGrant(err); refusal != nil {
			common.RespondError(c, code, err.Error(), common.ResponseOptions{Detail: refusal})
			return
		}
		common.RespondError(c, code, err.Error())
		return
	}
	common.RespondSuccess(c, result, "success")
}

func bindACLUpdate(c *gin.Context) (service.UpdateACLRequest, bool) {
	var req service.UpdateACLRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		common.RespondError(c, common.CodeArgumentError, "invalid request body")
		return req, false
	}
	return req, true
}

// GetDatasetACL handles GET /api/v1/datasets/:dataset_id/acl.
func (h *ACLHandler) GetDatasetACL(c *gin.Context) {
	view, code, err := h.acl.GetDatasetACL(c.Request.Context(), c.Param("dataset_id"))
	respondACL(c, view, code, err)
}

// UpdateDatasetACL handles PUT /api/v1/datasets/:dataset_id/acl.
func (h *ACLHandler) UpdateDatasetACL(c *gin.Context) {
	req, ok := bindACLUpdate(c)
	if !ok {
		return
	}
	view, code, err := h.acl.UpdateDatasetACL(c.Request.Context(), c.Param("dataset_id"), req)
	respondACL(c, view, code, err)
}

// GetDocumentACL handles GET /api/v1/documents/:id/acl.
func (h *ACLHandler) GetDocumentACL(c *gin.Context) {
	view, code, err := h.acl.GetDocumentACL(c.Request.Context(), c.Param("id"))
	respondACL(c, view, code, err)
}

// UpdateDocumentACL handles PUT /api/v1/documents/:id/acl.
func (h *ACLHandler) UpdateDocumentACL(c *gin.Context) {
	req, ok := bindACLUpdate(c)
	if !ok {
		return
	}
	view, code, err := h.acl.UpdateDocumentACL(c.Request.Context(), c.Param("id"), req)
	respondACL(c, view, code, err)
}

func (h *ACLHandler) ListResources(c *gin.Context) {
	page, err := strconv.Atoi(c.DefaultQuery("page", "1"))
	if err != nil {
		common.RespondError(c, common.CodeArgumentError, "invalid page")
		return
	}
	data, code, err := service.ListACLResources(c.Request.Context(), c.Query("dataset_id"), c.Query("q"), page)
	respondACL(c, data, code, err)
}

// SearchPrincipals handles GET /api/v1/acl/principals?q=&type=&limit=.
func (h *ACLHandler) SearchPrincipals(c *gin.Context) {
	limit, _ := strconv.Atoi(c.Query("limit"))
	found, code, err := h.acl.SearchPrincipals(c.Request.Context(), c.Query("q"), c.Query("type"), limit)
	respondACL(c, found, code, err)
}

func auditQuery(c *gin.Context) service.AuditQuery {
	number := func(key string) int64 {
		value, _ := strconv.ParseInt(c.Query(key), 10, 64)
		return value
	}
	return service.AuditQuery{
		EmployeeID:   c.Query("employee_id"),
		Purpose:      c.Query("purpose"),
		ResourceKind: c.Query("resource_kind"),
		ResourceID:   c.Query("resource_id"),
		SinceMillis:  number("since"),
		UntilMillis:  number("until"),
		Page:         int(number("page")),
		PageSize:     int(number("page_size")),
	}
}

// ListRetrievalAudit handles GET /api/v1/acl/audit/retrievals (company super admins only).
// Filters: employee_id, purpose, since/until (Unix milliseconds), page, page_size.
func (h *ACLHandler) ListRetrievalAudit(c *gin.Context) {
	page, code, err := service.ListRetrievalAudit(c.Request.Context(), auditQuery(c))
	respondACL(c, page, code, err)
}

// ListGrantAudit handles GET /api/v1/acl/audit/grants (company super admins only).
// Filters: employee_id, resource_kind, resource_id, since/until, page, page_size.
func (h *ACLHandler) ListGrantAudit(c *gin.Context) {
	page, code, err := service.ListGrantAudit(c.Request.Context(), auditQuery(c))
	respondACL(c, page, code, err)
}
