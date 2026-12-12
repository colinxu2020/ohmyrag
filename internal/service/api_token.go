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

	"ragflow/internal/common"
	"ragflow/internal/dao"
	"ragflow/internal/entity"
	"ragflow/internal/permission"
	"ragflow/internal/service/billing"
	"time"
)

// APIKeyResponse key response
type APIKeyResponse struct {
	UserID     string     `json:"user_id"`
	TenantID   string     `json:"tenant_id"`
	Token      string     `json:"token"`
	Source     *string    `json:"source,omitempty"`
	CreateTime *int64     `json:"create_time,omitempty"`
	CreateDate *time.Time `json:"create_date,omitempty"`
	UpdateTime *int64     `json:"update_time,omitempty"`
	UpdateDate *time.Time `json:"update_date,omitempty"`
}

// ListAPIKeys lists the caller’s keys in the current tenant.
func (s *SystemService) ListAPIKeys(ctx context.Context) ([]*APIKeyResponse, error) {
	tenantID, err := requireCurrentTenantID(ctx)
	if err != nil {
		return nil, err
	}
	userID := permission.UserIDFromContext(ctx)
	var keys []*entity.APIToken
	scope := dao.DB.WithContext(ctx).Where("tenant_id = ? AND user_id = ?", tenantID, userID)
	if err := scope.Find(&keys).Error; err != nil {
		return nil, err
	}

	responses := make([]*APIKeyResponse, len(keys))
	for i, key := range keys {
		responses[i] = &APIKeyResponse{
			UserID:     apiTokenUserID(key.UserID),
			TenantID:   key.TenantID,
			Token:      key.Token,
			Source:     key.Source,
			CreateTime: key.CreateTime,
			CreateDate: key.CreateDate,
			UpdateTime: key.UpdateTime,
			UpdateDate: key.UpdateDate,
		}
	}

	return responses, nil
}

// CreateAPIKeyRequest create key request
type CreateAPIKeyRequest struct {
	Name string `json:"name" form:"name"`
}

// CreateAPIKey creates a new API key for a tenant
func (s *SystemService) CreateAPIKey(ctx context.Context, req *CreateAPIKeyRequest) (*APIKeyResponse, error) {
	userID := permission.UserIDFromContext(ctx)
	tenantID, err := requireCurrentTenantID(ctx)
	if err != nil {
		return nil, err
	}
	APITokenDAO := dao.NewAPITokenDAO()

	APIToken := common.GenerateAPIToken()

	APIKeyData := &entity.APIToken{
		TenantID: tenantID,
		UserID:   &userID,
		Token:    APIToken,
	}

	if err := APITokenDAO.Create(ctx, dao.DB, APIKeyData); err != nil {
		return nil, err
	}
	if billingService := billing.Get(); billingService != nil && billingService.Enabled() {
		billingService.SyncAPITokenAccess(ctx, tenantID, APIToken)
	}

	return &APIKeyResponse{
		UserID:     userID,
		TenantID:   APIKeyData.TenantID,
		Token:      APIKeyData.Token,
		Source:     APIKeyData.Source,
		CreateTime: APIKeyData.CreateTime,
		CreateDate: APIKeyData.CreateDate,
		UpdateTime: APIKeyData.UpdateTime,
		UpdateDate: APIKeyData.UpdateDate,
	}, nil
}

func apiTokenUserID(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}

func (s *SystemService) DeleteAPIKey(ctx context.Context, key string) error {
	tenantID, err := requireCurrentTenantID(ctx)
	if err != nil {
		return err
	}
	result := dao.DB.WithContext(ctx).
		Where("tenant_id = ? AND user_id = ? AND token = ?", tenantID, permission.UserIDFromContext(ctx), key).
		Delete(&entity.APIToken{})
	if result.Error == nil && result.RowsAffected > 0 {
		if billingService := billing.Get(); billingService != nil && billingService.Enabled() {
			billingService.DeleteRateLimitKeys(ctx, key)
		}
	}
	return result.Error
}
