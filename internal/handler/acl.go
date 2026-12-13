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

// SearchPrincipals handles GET /api/v1/acl/principals?q=&type=&limit=.
func (h *ACLHandler) SearchPrincipals(c *gin.Context) {
	limit, _ := strconv.Atoi(c.Query("limit"))
	found, code, err := h.acl.SearchPrincipals(c.Request.Context(), c.Query("q"), c.Query("type"), limit)
	respondACL(c, found, code, err)
}
