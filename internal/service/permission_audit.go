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

package service

// Audit for company document grants:
//   - every employee search is recorded with its question (personal data:
//     super admins only, deleted after the retention period);
//   - every grant change is recorded in the same transaction as the change and
//     kept indefinitely.
// Searches by ohmyrag's own users are not recorded here.

import (
	"context"
	"fmt"
	"slices"
	"sort"
	"strings"
	"time"

	"gorm.io/gorm"

	"ragflow/internal/common"
	"ragflow/internal/dao"
	"ragflow/internal/entity"
	"ragflow/internal/observability"
	"ragflow/internal/permission"
	"ragflow/internal/server"
)

// RecordEmployeeRetrieval records an employee's search and the documents whose
// passages it returned. Callers must not return the results if this fails.
// purpose is entity.RetrievalPurposeDisplay or RetrievalPurposeTest; a
// model-bound request (permission.WithModelProvider) is recorded as
// RetrievalPurposeModel with its provider. Non-employee requests are not recorded.
func RecordEmployeeRetrieval(ctx context.Context, purpose string, datasetIDs []string, query string, chunks []map[string]interface{}) error {
	principals, employee := permission.PrincipalsFromContext(ctx)
	if !employee {
		return nil
	}
	observability.RetrievalFrom(ctx).Enter(observability.Audit)
	provider := ""
	if model, toModel := permission.ModelProviderFromContext(ctx); toModel {
		purpose, provider = entity.RetrievalPurposeModel, model
	}
	documents := map[string]bool{}
	for _, chunk := range chunks {
		for _, key := range []string{"document_id", "doc_id"} {
			if id, ok := chunk[key].(string); ok && id != "" {
				documents[id] = true
				break
			}
		}
	}
	documentIDs := make([]string, 0, len(documents))
	for id := range documents {
		documentIDs = append(documentIDs, id)
	}
	sort.Strings(documentIDs)
	datasets := slices.Clone(datasetIDs)
	sort.Strings(datasets)
	row := entity.RetrievalAudit{
		ID:          common.GenerateToken(),
		TenantID:    permission.TenantIDFromContext(ctx),
		UserID:      permission.UserIDFromContext(ctx),
		EmployeeID:  principals.EmployeeID,
		Purpose:     purpose,
		Provider:    provider,
		Query:       query,
		DatasetIDs:  strings.Join(slices.Compact(datasets), ","),
		DocumentIDs: strings.Join(documentIDs, ","),
		HitCount:    len(chunks),
	}
	if err := dao.DB.WithContext(ctx).Create(&row).Error; err != nil {
		return fmt.Errorf("record retrieval audit: %w", err)
	}
	return nil
}

// recordGrantChange writes a grant change inside the transaction that makes it.
// Nothing is written when before and after are equal.
func recordGrantChange(ctx context.Context, tx *gorm.DB, kind, id string, before, after map[string]any) error {
	changedBefore, changedAfter := entity.JSONMap{}, entity.JSONMap{}
	for key, value := range after {
		if fmt.Sprint(before[key]) != fmt.Sprint(value) {
			changedBefore[key], changedAfter[key] = before[key], value
		}
	}
	if len(changedAfter) == 0 {
		return nil
	}
	principals, _ := permission.PrincipalsFromContext(ctx)
	return tx.Create(&entity.GrantAudit{
		ID:           common.GenerateToken(),
		TenantID:     permission.TenantIDFromContext(ctx),
		UserID:       permission.UserIDFromContext(ctx),
		EmployeeID:   principals.EmployeeID,
		ResourceKind: kind,
		ResourceID:   id,
		Before:       changedBefore,
		After:        changedAfter,
	}).Error
}

// RecordDatasetCreatedGrants records, inside the creating transaction, the
// owner department and allowed providers an employee gave a new dataset.
func RecordDatasetCreatedGrants(ctx context.Context, tx *gorm.DB, dataset *entity.Knowledgebase) error {
	if _, employee := permission.PrincipalsFromContext(ctx); !employee {
		return nil
	}
	owner := ""
	if dataset.OwnerDepartmentID != nil {
		owner = *dataset.OwnerDepartmentID
	}
	return recordGrantChange(ctx, tx, entity.GrantResourceDataset, dataset.ID,
		map[string]any{"created": false},
		map[string]any{"created": true, "owner_department_id": owner, "allowed_providers": providerValue(dataset.AllowedProviders)})
}

// AuditQuery filters an audit listing. Zero values mean "any".
type AuditQuery struct {
	EmployeeID   string
	Purpose      string
	ResourceKind string
	ResourceID   string
	SinceMillis  int64
	UntilMillis  int64
	Page         int
	PageSize     int
}

// AuditPage is one page of audit rows, newest first.
type AuditPage[T any] struct {
	Items []T   `json:"items"`
	Total int64 `json:"total"`
}

func requireSuperAdmin(ctx context.Context) error {
	principals, employee := permission.PrincipalsFromContext(ctx)
	if !employee || !principals.SuperAdmin {
		return &aclError{code: common.CodeForbidden, message: "only company super admins read the audit"}
	}
	return nil
}

func pageAudit[T any](query *gorm.DB, q AuditQuery) (*AuditPage[T], error) {
	if q.SinceMillis > 0 {
		query = query.Where("create_time >= ?", q.SinceMillis)
	}
	if q.UntilMillis > 0 {
		query = query.Where("create_time < ?", q.UntilMillis)
	}
	query = query.Session(&gorm.Session{})
	page := &AuditPage[T]{Items: []T{}}
	if err := query.Count(&page.Total).Error; err != nil {
		return nil, err
	}
	if q.PageSize <= 0 || q.PageSize > 200 {
		q.PageSize = 50
	}
	if q.Page <= 0 {
		q.Page = 1
	}
	err := query.Order("create_time DESC, id DESC").Limit(q.PageSize).Offset((q.Page - 1) * q.PageSize).Find(&page.Items).Error
	return page, err
}

// ListRetrievalAudit lists employee searches (super admins only).
func ListRetrievalAudit(ctx context.Context, q AuditQuery) (*AuditPage[entity.RetrievalAudit], common.ErrorCode, error) {
	if err := requireSuperAdmin(ctx); err != nil {
		code, err := fromErr(err)
		return nil, code, err
	}
	query := dao.DB.WithContext(ctx).Model(&entity.RetrievalAudit{}).Where("tenant_id = ?", permission.TenantIDFromContext(ctx))
	if q.EmployeeID != "" {
		query = query.Where("employee_id = ?", q.EmployeeID)
	}
	if q.Purpose != "" {
		query = query.Where("purpose = ?", q.Purpose)
	}
	page, err := pageAudit[entity.RetrievalAudit](query, q)
	if err != nil {
		return nil, common.CodeServerError, err
	}
	return page, common.CodeSuccess, nil
}

// ListGrantAudit lists grant changes (super admins only).
func ListGrantAudit(ctx context.Context, q AuditQuery) (*AuditPage[entity.GrantAudit], common.ErrorCode, error) {
	if err := requireSuperAdmin(ctx); err != nil {
		code, err := fromErr(err)
		return nil, code, err
	}
	query := dao.DB.WithContext(ctx).Model(&entity.GrantAudit{}).Where("tenant_id = ?", permission.TenantIDFromContext(ctx))
	if q.EmployeeID != "" {
		query = query.Where("employee_id = ?", q.EmployeeID)
	}
	if q.ResourceKind != "" {
		query = query.Where("resource_kind = ?", q.ResourceKind)
	}
	if q.ResourceID != "" {
		query = query.Where("resource_id = ?", q.ResourceID)
	}
	page, err := pageAudit[entity.GrantAudit](query, q)
	if err != nil {
		return nil, common.CodeServerError, err
	}
	return page, common.CodeSuccess, nil
}

// PurgeRetrievalAudit deletes search audit rows older than days.
func PurgeRetrievalAudit(ctx context.Context, db *gorm.DB, days int, now time.Time) (int64, error) {
	cutoff := now.Add(-time.Duration(days) * 24 * time.Hour).UnixMilli()
	result := db.WithContext(ctx).Where("create_time < ?", cutoff).Delete(&entity.RetrievalAudit{})
	return result.RowsAffected, result.Error
}

// RunRetrievalAuditRetention purges expired search audit rows now and then
// daily until ctx ends. Safe to run in several API replicas at once.
func RunRetrievalAuditRetention(ctx context.Context) {
	days := 30
	if cfg := server.GetConfig(); cfg != nil {
		days = cfg.GetPhase1Config().RetrievalAuditDays
	}
	if days <= 0 {
		days = 30
	}
	for {
		if deleted, err := PurgeRetrievalAudit(ctx, dao.DB, days, time.Now()); err != nil {
			common.Error("purge retrieval audit", err)
		} else if deleted > 0 {
			common.Info(fmt.Sprintf("purged %d retrieval audit rows older than %d days", deleted, days))
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(24 * time.Hour):
		}
	}
}
