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
	"time"

	"github.com/gin-gonic/gin"

	"net/http"
	"ragflow/internal/dao"
	"ragflow/internal/mcp"
	"ragflow/internal/permission"
	"ragflow/internal/server"
	"ragflow/internal/server/config"
	"ragflow/internal/service/chunk"
	dataset "ragflow/internal/service/dataset"
)

// MCPServerHandler handles MCP protocol requests (JSON-RPC over HTTP).
// It exposes RAGFlow capabilities as MCP tools to external AI clients.
type MCPServerHandler struct {
	employee         mcp.EmployeeTools
	listDatasetsFunc func(ctx context.Context, page, pageSize int, orderby string, desc bool) ([]map[string]interface{}, int64, error)
	retrievalFunc    func(ctx context.Context, req mcp.RetrievalRequest) (string, error)
}

// NewMCPServerHandler shares the service callbacks between API and standalone transports.
func NewMCPServerHandler(ds *dataset.DatasetService) *MCPServerHandler {
	return &MCPServerHandler{
		employee: &employeeKB{datasets: ds, chunks: chunk.NewChunkService()},
		listDatasetsFunc: func(ctx context.Context, page, pageSize int, orderby string, desc bool) ([]map[string]interface{}, int64, error) {
			return mcpListDatasets(ctx, ds, page, pageSize, orderby, desc)
		},
		retrievalFunc: func(ctx context.Context, req mcp.RetrievalRequest) (string, error) {
			return mcpRetrieval(ctx, ds, req)
		},
	}
}

func (h *MCPServerHandler) newTransport(resolveIdentity func(context.Context, string) (context.Context, error), opts mcp.Options) *mcp.Handler {
	return mcp.NewIdentityHandler(resolveIdentity, func() mcp.Connector {
		connector := mcp.NewServiceConnector(h.listDatasetsFunc, h.retrievalFunc)
		connector.Employee = h.employee
		return connector
	}, opts)
}

// NewStandalone validates the configured identity before creating transport sessions.
// Self-host mode intentionally gives trusted clients the configured user's identity;
// host mode resolves each request's credentials independently.
func (h *MCPServerHandler) NewStandalone(ctx context.Context, auth *AuthHandler, cfg config.MCPConfig) (*mcp.Handler, error) {
	resolveIdentity := func(ctx context.Context, authorization string) (context.Context, error) {
		if cfg.LaunchMode == "self-host" {
			authorization = cfg.HostAPIKey
		}
		identity, err := auth.ResolveMCPIdentity(ctx, authorization)
		if err != nil {
			return nil, err
		}
		// Employee calls must use the authenticated, stateless company API.
		if identity.Principals != nil {
			return nil, permission.ErrPermissionDenied
		}
		return identity.Context(ctx), nil
	}
	if cfg.LaunchMode == "self-host" {
		authCtx, cancel := context.WithTimeout(ctx, 60*time.Second)
		_, err := resolveIdentity(authCtx, "")
		cancel()
		if err != nil {
			return nil, errors.New("invalid configured MCP API key")
		}
	}
	return h.newTransport(resolveIdentity, mcp.Options{SSE: cfg.SSE, StreamableHTTP: cfg.StreamableHTTP, JSONResponse: cfg.JSONResponse}), nil
}

// HandleMCP is the Gin handler for the MCP endpoint. It reads the JSON-RPC
// request body, creates a connector for the authenticated user, and returns
// the JSON-RPC response. The endpoint is placed behind AuthMiddleware so the
// user is already resolved from a user token or API key.
//
// @Summary MCP Endpoint (JSON-RPC over HTTP)
// @Tags mcp
// @Accept json
// @Produce json
// @Router /api/v1/mcp [post]
func (h *MCPServerHandler) HandleMCP(c *gin.Context) {
	// A service key cannot stand in for an employee in company mode.
	if cfg := server.GetConfig(); cfg != nil && cfg.GetPhase1Config().Enabled() {
		if _, ok := permission.PrincipalsFromContext(c.Request.Context()); !ok {
			c.AbortWithStatus(http.StatusForbidden)
			return
		}
	}
	hdl := h.newTransport(func(ctx context.Context, _ string) (context.Context, error) {
		if permission.UserIDFromContext(ctx) == "" {
			return nil, permission.ErrUnauthenticated
		}
		return ctx, nil
	}, mcp.Options{StreamableHTTP: true, JSONResponse: true})
	defer hdl.Close()
	request := c.Request.Clone(c.Request.Context())
	request.URL.Path = "/mcp"
	// Preserve the legacy REST contract: callers historically sent ordinary
	// JSON without Streamable HTTP's dual Accept header.
	if accept := request.Header.Get("Accept"); accept == "" || accept == "application/json" {
		request.Header.Set("Accept", "application/json, text/event-stream")
	}
	hdl.ServeHTTP(c.Writer, request)
}

// mcpListDatasets wraps DatasetService.ListDatasets for the MCP tool handler,
// filling in default values for parameters that the MCP tool does not expose.
func mcpListDatasets(ctx context.Context, ds *dataset.DatasetService, page, pageSize int, orderby string, desc bool) ([]map[string]interface{}, int64, error) {
	if permission.UserIDFromContext(ctx) == "" {
		return nil, 0, permission.ErrUnauthenticated
	}
	data, total, _, err := ds.ListDatasets(ctx,
		"", "", page, pageSize, []dao.OrderTerm{{Column: orderby, Desc: desc}},
		"", nil, "", "", nil, 0,
	)
	return data, total, err
}
