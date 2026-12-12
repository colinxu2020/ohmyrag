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

package service

import (
	"context"
	"fmt"
	"math"
	"strings"

	"gorm.io/gorm"

	"ragflow/internal/common"
	"ragflow/internal/dao"
	"ragflow/internal/entity"
	"ragflow/internal/permission"
)

// SearchService search service
type SearchService struct {
	searchDAO  *dao.SearchDAO
	datasetDAO *dao.KnowledgebaseDAO
}

// NewSearchService create search service
func NewSearchService() *SearchService {
	return &SearchService{
		searchDAO:  dao.NewSearchDAO(),
		datasetDAO: dao.NewKnowledgebaseDAO(),
	}
}

// SearchWithTenantInfo search with tenant info
type SearchWithTenantInfo struct {
	*entity.Search
	Nickname     string `json:"nickname"`
	TenantAvatar string `json:"tenant_avatar,omitempty"`
}

// ListSearchAppsRequest list search apps request
type ListSearchAppsRequest struct {
	OwnerIDs []string `json:"owner_ids,omitempty"`
}

// ListSearchAppsResponse list search apps response
type ListSearchAppsResponse struct {
	SearchApps []map[string]interface{} `json:"search_apps"`
	Total      int64                    `json:"total"`
}

type SearchPermissionFilter struct {
	ID    string `json:"id"`
	Count int64  `json:"count"`
}

type SearchFiltersResponse struct {
	Filter struct {
		Owner      []*entity.SearchOwnerFilter `json:"owner"`
		Permission []SearchPermissionFilter    `json:"permission,omitempty"`
	} `json:"filter"`
	Total int64 `json:"total"`
}

// ListSearches list search apps with advanced filtering (equivalent to list_search_app)
func (s *SearchService) ListSearches(ctx context.Context, keywords string, page, pageSize int, terms []dao.OrderTerm, ownerIDs []string, permissionFilter int32) (*ListSearchAppsResponse, error) {
	checker := permission.NewDatabaseChecker(dao.DB)
	scope, err := checker.QueryScope(ctx, permission.ScopeQuery{
		Kind:             permission.ResourceKindSearchApp,
		Operation:        permission.OperationRead,
		PermissionFilter: permissionFilter,
	})
	if err != nil {
		return nil, err
	}
	searches, total, err := s.searchDAO.ListByQueryScope(ctx, dao.DB, scope, ownerIDs, page, pageSize, terms, keywords)
	if err != nil {
		return nil, err
	}

	// Convert to response format
	searchApps := make([]map[string]interface{}, len(searches))
	refs := make([]permission.ResourceRef, 0, len(searches))
	for _, search := range searches {
		refs = append(refs, permission.ResourceRef{
			Kind: permission.ResourceKindSearchApp,
			ID:   search.ID,
		})
	}
	accesses, err := checker.ResolveAccesses(ctx, refs)
	if err != nil {
		return nil, err
	}
	for i, search := range searches {
		ref := permission.ResourceRef{Kind: permission.ResourceKindSearchApp, ID: search.ID}
		access, ok := accesses[ref]
		if !ok {
			access, err = checker.ResolveAccess(ctx, ref)
			if err != nil {
				return nil, err
			}
		}
		searchApps[i] = s.toSearchAppResponse(search)
		searchApps[i]["operator_permission"] = access.PermissionMask
	}
	return &ListSearchAppsResponse{
		SearchApps: searchApps,
		Total:      total,
	}, nil
}

func (s *SearchService) ListSearchFilters(ctx context.Context) (*SearchFiltersResponse, error) {
	cachedCtx := permission.WithRequestCache(ctx)
	checker := permission.NewDatabaseChecker(dao.DB)
	scopeQuery := permission.ScopeQuery{
		Kind:      permission.ResourceKindSearchApp,
		Operation: permission.OperationRead,
	}
	scope, err := checker.QueryScope(cachedCtx, scopeQuery)
	if err != nil {
		return nil, err
	}
	var total int64
	if err := scope.Apply(dao.DB.WithContext(cachedCtx).Model(&entity.Search{})).Count(&total).Error; err != nil {
		return nil, err
	}
	owners, err := s.searchDAO.GetOwnerFilterByQuery(cachedCtx, scope.Apply(dao.DB.WithContext(cachedCtx).Model(&entity.Search{})))
	if err != nil {
		return nil, err
	}
	resp := &SearchFiltersResponse{Total: total}
	resp.Filter.Owner = owners
	resp.Filter.Permission = make([]SearchPermissionFilter, 0)
	if !permission.ResourcePermissionFilterEnabled() {
		return resp, nil
	}
	for _, option := range []struct {
		id         string
		permission int32
	}{
		{"read", permission.ResourcePermissionRead},
		{"write", permission.ResourcePermissionWrite},
		{"manage", permission.ResourcePermissionManage},
		{"owner", permission.ResourcePermissionOwner},
	} {
		filterQuery := scopeQuery
		filterQuery.PermissionFilter = option.permission
		filterScope, err := checker.QueryScope(cachedCtx, filterQuery)
		if err != nil {
			return nil, err
		}
		var count int64
		if err := filterScope.Apply(dao.DB.WithContext(cachedCtx).Model(&entity.Search{})).Count(&count).Error; err != nil {
			return nil, err
		}
		if count > 0 {
			resp.Filter.Permission = append(resp.Filter.Permission, SearchPermissionFilter{ID: option.id, Count: count})
		}
	}
	return resp, nil
}

// toSearchAppResponse converts search model to response format
func (s *SearchService) toSearchAppResponse(search *entity.SearchListItem) map[string]interface{} {
	nickname := ""
	if search.Nickname != nil {
		nickname = *search.Nickname
	}
	if nickname == "" {
		nickname = search.UserID
	}
	result := map[string]interface{}{
		"id":            search.ID,
		"user_id":       search.UserID,
		"tenant_id":     search.TenantID,
		"name":          search.Name,
		"description":   search.Description,
		"created_by":    search.CreatedBy,
		"status":        search.Status,
		"create_time":   search.CreateTime,
		"update_time":   search.UpdateTime,
		"search_config": BuildSearchConfigResponse(map[string]interface{}(search.SearchConfig)),
		"nickname":      nickname,
	}

	if search.Avatar != nil {
		result["avatar"] = *search.Avatar
	}
	if search.TenantAvatar != nil {
		result["tenant_avatar"] = *search.TenantAvatar
	}

	return result
}

// CreateSearchResponse create search response
// Returns {"search_id": <search id>}.
type CreateSearchResponse struct {
	SearchID string `json:"search_id"` // UUID format
}

// CreateSearch creates a new search app
// Steps:
// 1. Get JSON request body with name (required) and description (optional)
// 2. Validate name is a string, non-empty, and at most 128 characters
// 3. Generate unique name using duplicate_name(SearchService.query, name, tenant_id)
// 4. Generate UUID for search ID
// 5. Set fields: id, name, description, tenant_id, created_by
// 6. Save to database within DB.atomic() transaction
// 7. Return {search_id: id} on success
func (s *SearchService) CreateSearch(ctx context.Context, name string, description *string) (*CreateSearchResponse, error) {
	userID := strings.TrimSpace(permission.UserIDFromContext(ctx))
	tenantID, err := requireCurrentTenantID(ctx)
	if err != nil {
		return nil, err
	}
	if err := permission.NewDatabaseChecker(dao.DB).CheckFeature(ctx, "search", permission.ActionWrite); err != nil {
		return nil, err
	}
	if err := common.ValidateNameRunes(name, common.NameLimit128); err != nil {
		return nil, err
	}

	// Generate UUID for search ID (same as Python get_uuid())
	searchID := common.GenerateUUID()

	// Generate unique name (same as Python duplicate_name)
	// search.name is a 128-character column; keep generated names within it.
	uniqueName, err := common.UniqueName(name, common.NameLimit128, func(candidate string) (bool, error) {
		existing, err := s.searchDAO.GetByNameAndTenant(ctx, dao.DB, candidate, tenantID)
		if err != nil {
			return false, err
		}
		return len(existing) > 0, nil
	})

	if err != nil {
		return nil, err
	}

	// Create search entity
	search := &entity.Search{
		ID:           searchID,
		UserID:       userID,
		TenantID:     tenantID,
		Name:         uniqueName,
		CreatedBy:    userID,
		SearchConfig: make(entity.JSONMap),
	}

	if description != nil {
		search.Description = description
	}

	// Set default status ("1" = valid/active, same as Python StatusEnum.VALID.value)
	status := "1"
	search.Status = &status

	// Save to database
	if err = dao.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := s.searchDAO.Create(ctx, tx, search); err != nil {
			return err
		}
		return permission.NewDatabaseChecker(tx).GrantResourceOwner(ctx, permission.ResourceRef{Kind: permission.ResourceKindSearchApp, ID: search.ID})
	}); err != nil {
		return nil, fmt.Errorf("failed to create search: %w", err)
	}

	return &CreateSearchResponse{
		SearchID: searchID,
	}, nil
}

func (s *SearchService) GetSearchDetail(ctx context.Context, searchID string) (*entity.Search, error) {
	if err := permission.NewDatabaseChecker(dao.DB).CheckResource(ctx, permission.ResourceRef{
		Kind: permission.ResourceKindSearchApp,
		ID:   searchID,
	}, permission.OperationRead); err != nil {
		return nil, err
	}
	search, err := s.searchDAO.GetByID(ctx, dao.DB, searchID)
	if err != nil {
		return nil, fmt.Errorf("can't find this Search App")
	}

	return search, nil
}

func (s *SearchService) GetSearchOperatorPermission(ctx context.Context, searchID string) (int32, error) {
	access, err := permission.NewDatabaseChecker(dao.DB).ResolveAccess(ctx, permission.ResourceRef{
		Kind: permission.ResourceKindSearchApp,
		ID:   searchID,
	})
	if err != nil {
		return 0, err
	}
	return access.PermissionMask, nil
}

// DeleteSearch deletes a search app by ID
func (s *SearchService) DeleteSearch(ctx context.Context, searchID string) error {
	if err := permission.NewDatabaseChecker(dao.DB).CheckResource(ctx, permission.ResourceRef{
		Kind: permission.ResourceKindSearchApp,
		ID:   searchID,
	}, permission.OperationDelete); err != nil {
		return err
	}
	if err := s.searchDAO.DeleteByID(ctx, dao.DB, searchID); err != nil {
		return fmt.Errorf("failed to delete search App %s: %w", searchID, err)
	}

	return nil
}

func floatFromSearchConfig(value interface{}) (float64, bool) {
	switch value.(type) {
	case float64, float32, int, int64:
		f, ok := common.ToFloat(value)
		if ok && !math.IsNaN(f) && !math.IsInf(f, 0) {
			return f, true
		}
	}
	return 0, false
}

// BuildSearchConfigResponse returns the public search configuration without
// exposing the internally persisted vector weight.
func BuildSearchConfigResponse(searchConfig map[string]interface{}) map[string]interface{} {
	result := make(map[string]interface{}, len(searchConfig))
	for key, value := range searchConfig {
		result[key] = value
	}
	if _, exists := result["keywords_similarity_weight"]; !exists {
		if vectorWeight, ok := floatFromSearchConfig(result["vector_similarity_weight"]); ok {
			result["keywords_similarity_weight"] = 1 - vectorWeight
		}
	}
	delete(result, "vector_similarity_weight")
	return result
}

// UpdateSearchRequest update search request
// Required fields: name, search_config
// Optional fields: description
// Immutable fields: search_id, tenant_id, created_by, update_time, id (will be removed)
type UpdateSearchRequest struct {
	Name         string                 `json:"name" binding:"required"`
	Description  *string                `json:"description,omitempty"`
	SearchConfig map[string]interface{} `json:"search_config" binding:"required"`
	Avatar       *string                `json:"avatar,omitempty"`
}

func (s *SearchService) UpdateSearch(ctx context.Context, searchID string, req *UpdateSearchRequest) (*entity.Search, error) {
	if err := checkSearchUpdatePermission(ctx, searchID); err != nil {
		return nil, err
	}

	search, err := s.searchDAO.GetByID(ctx, dao.DB, searchID)
	if err != nil {
		return nil, fmt.Errorf("cannot find search %s", searchID)
	}

	// Check for duplicate names within the Search App's tenant.
	trimmedName := strings.TrimSpace(req.Name)
	if err := common.ValidateNameRunes(trimmedName, common.NameLimit128); err != nil {
		return nil, err
	}
	available, err := common.NameAvailable(search.Name, trimmedName, func(candidate string) (bool, error) {
		existing, err := s.searchDAO.GetByNameAndTenant(ctx, dao.DB, candidate, search.TenantID)
		if err != nil {
			return false, err
		}
		return len(existing) > 0, nil
	})
	if err != nil {
		return nil, err
	}
	if !available {
		return nil, fmt.Errorf("duplicated search name")
	}
	if err := NormalizeSimilarityWeights(req.SearchConfig); err != nil {
		return nil, err
	}

	// Merge the provided search configuration into the stored configuration.
	currentConfig := search.SearchConfig
	if currentConfig == nil {
		currentConfig = make(entity.JSONMap)
	}
	mergedConfig := make(entity.JSONMap)
	// Copy current config
	for k, v := range currentConfig {
		mergedConfig[k] = v
	}
	// Merge new config
	for k, v := range req.SearchConfig {
		mergedConfig[k] = v
	}

	// Keep ownership and identity fields immutable.
	updates := map[string]interface{}{
		"name":          trimmedName,
		"search_config": mergedConfig,
	}

	if req.Description != nil {
		updates["description"] = *req.Description
	}
	if req.Avatar != nil {
		updates["avatar"] = *req.Avatar
	}

	// Persist the update and reload the resource.
	if err = s.searchDAO.UpdateByID(ctx, dao.DB, searchID, updates); err != nil {
		return nil, fmt.Errorf("failed to update search: %w", err)
	}

	updatedSearch, err := s.searchDAO.GetByID(ctx, dao.DB, searchID)
	if err != nil {
		return nil, fmt.Errorf("failed to fetch updated search: %w", err)
	}

	return updatedSearch, nil
}

// GetDetail returns Search App configuration to a caller that is executing it.
func (s *SearchService) GetDetail(ctx context.Context, searchID string) (map[string]interface{}, error) {
	if err := permission.NewDatabaseChecker(dao.DB).CheckResource(ctx, permission.ResourceRef{
		Kind: permission.ResourceKindSearchApp,
		ID:   searchID,
	}, permission.OperationRun); err != nil {
		return nil, err
	}
	search, err := s.searchDAO.GetByID(ctx, dao.DB, searchID)
	if err != nil {
		return nil, err
	}

	result := map[string]interface{}{
		"id":            search.ID,
		"tenant_id":     search.TenantID,
		"name":          search.Name,
		"description":   search.Description,
		"created_by":    search.CreatedBy,
		"status":        search.Status,
		"create_time":   search.CreateTime,
		"update_time":   search.UpdateTime,
		"search_config": map[string]interface{}(search.SearchConfig),
	}
	access, err := permission.NewDatabaseChecker(dao.DB).ResolveAccess(ctx, permission.ResourceRef{
		Kind: permission.ResourceKindSearchApp,
		ID:   search.ID,
	})
	if err != nil {
		return nil, err
	}
	result["operator_permission"] = access.PermissionMask

	if search.Avatar != nil {
		result["avatar"] = *search.Avatar
	}

	return result, nil
}
