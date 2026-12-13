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

// Managing company document grants (who may read a dataset's documents or one
// document, and which cloud models passages may go to). Only company employees
// who manage the dataset may read or change its grants: super admins, and
// admins whose managed departments include the dataset's owner department.
// Users, groups and departments live in phase1-server; grants store their tags.

import (
	"context"
	stderrors "errors"
	"fmt"
	"slices"
	"sort"
	"strings"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"ragflow/internal/common"
	"ragflow/internal/dao"
	"ragflow/internal/entity"
	"ragflow/internal/permission"
	permissionresponse "ragflow/internal/permission/response"
	"ragflow/internal/phase1"
)

// MaxGrantsPerResource bounds one grant list.
const MaxGrantsPerResource = 500

// knownProviders are the cloud models passages may be sent to.
var knownProviders = []string{"deepseek", "openai"}

// ACLPrincipal is a granted (or grantable) user, group or department.
type ACLPrincipal struct {
	Type   string `json:"type"`
	ID     string `json:"id"`
	Name   string `json:"name,omitempty"`
	Detail string `json:"detail,omitempty"`
	// OwnerDepartmentID is set for groups.
	OwnerDepartmentID *string `json:"owner_department_id,omitempty"`
	Active            bool    `json:"active"`
	// Missing marks a granted principal phase1-server no longer knows.
	Missing bool `json:"missing,omitempty"`
}

// ACLView is a dataset's or a document's grants.
type ACLView struct {
	ResourceKind string `json:"resource_kind"`
	ResourceID   string `json:"resource_id"`
	// DatasetID is the dataset a document belongs to.
	DatasetID string `json:"dataset_id,omitempty"`
	// OwnerDepartment is the department that manages a dataset.
	OwnerDepartment *ACLPrincipal `json:"owner_department,omitempty"`
	// ACLMode is "inherit" or "override" for documents.
	ACLMode          string         `json:"acl_mode,omitempty"`
	AllowedProviders []string       `json:"allowed_providers"`
	Grants           []ACLPrincipal `json:"grants"`
}

// ACLGrant names one principal to grant to.
type ACLGrant struct {
	Type string `json:"type"`
	ID   string `json:"id"`
}

// UpdateACLRequest changes grants. Omitted fields keep their value; Grants,
// when present, replaces the whole list.
type UpdateACLRequest struct {
	OwnerDepartmentID *string     `json:"owner_department_id,omitempty"` // datasets only
	ACLMode           *string     `json:"acl_mode,omitempty"`            // documents only
	AllowedProviders  *[]string   `json:"allowed_providers,omitempty"`
	Grants            *[]ACLGrant `json:"grants,omitempty"`
}

// ACLService reads and changes grants.
type ACLService struct{}

// NewACLService returns the grant management service.
func NewACLService() *ACLService { return &ACLService{} }

type aclError struct {
	code    common.ErrorCode
	message string
}

func (e *aclError) Error() string { return e.message }

func aclFail(code common.ErrorCode, format string, args ...any) (*ACLView, common.ErrorCode, error) {
	return nil, code, &aclError{code: code, message: fmt.Sprintf(format, args...)}
}

// fromErr maps permission, directory and database errors to a response code.
func fromErr(err error) (common.ErrorCode, error) {
	var aclErr *aclError
	switch {
	case stderrors.As(err, &aclErr):
		return aclErr.code, err
	case permissionresponse.IsPermissionError(err):
		return permissionresponse.Normalize(err)
	case stderrors.Is(err, phase1.ErrUnavailable), stderrors.Is(err, ErrEmployeeAuthDisabled):
		return common.CodeServerError, fmt.Errorf("identity service unavailable")
	case stderrors.Is(err, phase1.ErrAdminRequired):
		return common.CodeForbidden, err
	case stderrors.Is(err, phase1.ErrInvalidRequest):
		return common.CodeArgumentError, fmt.Errorf("invalid principal")
	}
	return common.CodeServerError, err
}

// employeeAdmin returns the caller's principals; only employees manage grants.
func employeeAdmin(ctx context.Context) (permission.Principals, error) {
	principals, employee := permission.PrincipalsFromContext(ctx)
	if !employee {
		return principals, &aclError{code: common.CodeForbidden, message: "only company employees manage grants"}
	}
	return principals, nil
}

func directory() (employeeIntrospector, error) {
	client, _ := employeeDirectory()
	if client == nil {
		return nil, ErrEmployeeAuthDisabled
	}
	return client, nil
}

// normalizeProviders validates and canonicalizes a provider list ("" = none).
func normalizeProviders(providers []string) (string, error) {
	seen := map[string]bool{}
	for _, provider := range providers {
		provider = strings.ToLower(strings.TrimSpace(provider))
		if !slices.Contains(knownProviders, provider) {
			return "", &aclError{code: common.CodeArgumentError,
				message: fmt.Sprintf("unknown model provider %q (allowed: %s)", provider, strings.Join(knownProviders, ", "))}
		}
		seen[provider] = true
	}
	list := make([]string, 0, len(seen))
	for provider := range seen {
		list = append(list, provider)
	}
	sort.Strings(list)
	return strings.Join(list, ","), nil
}

func providerValue(list *string) string {
	if list == nil {
		return ""
	}
	return *list
}

func splitProviders(list string) []string {
	providers := []string{}
	for _, provider := range strings.Split(list, ",") {
		if provider = strings.TrimSpace(provider); provider != "" {
			providers = append(providers, provider)
		}
	}
	return providers
}

func manages(principals permission.Principals, departmentID string) bool {
	return principals.SuperAdmin || (departmentID != "" && slices.Contains(principals.ManagedDepartmentIDs, departmentID))
}

func loadDataset(ctx context.Context, datasetID string) (*entity.Knowledgebase, error) {
	var dataset entity.Knowledgebase
	err := dao.DB.WithContext(ctx).Take(&dataset, "id = ? AND status = ?", datasetID, string(entity.StatusValid)).Error
	if stderrors.Is(err, gorm.ErrRecordNotFound) {
		return nil, permission.ErrResourceNotFound
	}
	return &dataset, err
}

func loadDocument(ctx context.Context, documentID string) (*entity.Document, error) {
	var document entity.Document
	err := dao.DB.WithContext(ctx).Take(&document, "id = ?", documentID).Error
	if stderrors.Is(err, gorm.ErrRecordNotFound) {
		return nil, permission.ErrResourceNotFound
	}
	return &document, err
}

// requireManage checks the caller may change the dataset (and its documents' grants).
func requireManage(ctx context.Context, datasetID string) error {
	return permission.NewDatabaseChecker(dao.DB).CheckResource(ctx,
		permission.ResourceRef{Kind: permission.ResourceKindDataset, ID: datasetID}, permission.OperationShare)
}

func grantTags(ctx context.Context, kind, id string) ([]string, error) {
	var tags []string
	err := dao.DB.WithContext(ctx).Model(&entity.ResourceGrant{}).
		Where("resource_kind = ? AND resource_id = ?", kind, id).Order("principal_tag").Pluck("principal_tag", &tags).Error
	return tags, err
}

// describe resolves tags to named principals; unknown ones are marked missing.
func describe(ctx context.Context, tags []string) ([]ACLPrincipal, error) {
	refs := make([]phase1.PrincipalRef, 0, len(tags))
	for _, tag := range tags {
		if principalType, id, ok := phase1.ParseTag(tag); ok {
			refs = append(refs, phase1.PrincipalRef{Type: principalType, ID: id})
		}
	}
	found, err := resolveInBatches(ctx, refs)
	if err != nil {
		return nil, err
	}
	byTag := make(map[string]phase1.Principal, len(found))
	for _, principal := range found {
		byTag[phase1.Tag(principal.Type, principal.ID)] = principal
	}
	out := make([]ACLPrincipal, 0, len(refs))
	for _, ref := range refs {
		principal, ok := byTag[phase1.Tag(ref.Type, ref.ID)]
		if !ok {
			out = append(out, ACLPrincipal{Type: ref.Type, ID: ref.ID, Missing: true})
			continue
		}
		out = append(out, ACLPrincipal{Type: principal.Type, ID: principal.ID, Name: principal.Name,
			Detail: principal.Detail, OwnerDepartmentID: principal.OwnerDepartmentID, Active: principal.Active})
	}
	return out, nil
}

// resolveBatchSize is phase1-server's limit on one resolve request.
const resolveBatchSize = 500

// resolveInBatches resolves any number of principals within phase1-server's
// per-request limit (a full grant list plus the owner department exceeds it).
func resolveInBatches(ctx context.Context, refs []phase1.PrincipalRef) ([]phase1.Principal, error) {
	client, err := directory()
	if err != nil {
		return nil, err
	}
	var found []phase1.Principal
	for start := 0; start < len(refs); start += resolveBatchSize {
		batch, err := client.ResolvePrincipals(ctx, refs[start:min(start+resolveBatchSize, len(refs))])
		if err != nil {
			return nil, err
		}
		found = append(found, batch...)
	}
	return found, nil
}

// validateGrants checks a requested grant list and returns its tags. Every
// principal must exist (users must be active); groups newly added by a
// department admin must be owned inside the admin's managed departments.
func validateGrants(ctx context.Context, principals permission.Principals, current []string, requested []ACLGrant) ([]string, error) {
	if len(requested) > MaxGrantsPerResource {
		return nil, &aclError{code: common.CodeArgumentError, message: fmt.Sprintf("at most %d grants", MaxGrantsPerResource)}
	}
	refs := make([]phase1.PrincipalRef, 0, len(requested))
	tags := make([]string, 0, len(requested))
	seen := map[string]bool{}
	for _, grant := range requested {
		id := strings.ToLower(strings.TrimSpace(grant.ID))
		if _, err := uuid.Parse(id); err != nil || phase1.Tag(grant.Type, id) == "" {
			return nil, &aclError{code: common.CodeArgumentError, message: fmt.Sprintf("invalid grant %s:%s", grant.Type, grant.ID)}
		}
		tag := phase1.Tag(grant.Type, id)
		if seen[tag] {
			continue
		}
		seen[tag] = true
		tags = append(tags, tag)
		refs = append(refs, phase1.PrincipalRef{Type: grant.Type, ID: id})
	}
	if len(refs) == 0 {
		return tags, nil
	}
	client, err := directory()
	if err != nil {
		return nil, err
	}
	found, err := client.ResolvePrincipals(ctx, refs)
	if err != nil {
		return nil, err
	}
	byTag := make(map[string]phase1.Principal, len(found))
	for _, principal := range found {
		byTag[phase1.Tag(principal.Type, principal.ID)] = principal
	}
	for _, tag := range tags {
		principal, ok := byTag[tag]
		switch {
		case !ok:
			return nil, &aclError{code: common.CodeArgumentError, message: "unknown principal " + tag}
		case principal.Type == phase1.PrincipalUser && !principal.Active:
			return nil, &aclError{code: common.CodeArgumentError, message: "disabled user " + tag}
		case principal.Type == phase1.PrincipalGroup && !slices.Contains(current, tag) && !principals.SuperAdmin &&
			(principal.OwnerDepartmentID == nil || !manages(principals, *principal.OwnerDepartmentID)):
			return nil, &aclError{code: common.CodeForbidden, message: "granting to a group outside your admin scope needs a super admin: " + tag}
		}
	}
	sort.Strings(tags)
	return tags, nil
}

// validateDepartment checks that departmentID names an existing department the caller manages.
func validateDepartment(ctx context.Context, principals permission.Principals, departmentID string) (string, error) {
	departmentID = strings.ToLower(strings.TrimSpace(departmentID))
	if _, err := uuid.Parse(departmentID); err != nil {
		return "", &aclError{code: common.CodeArgumentError, message: "invalid owner_department_id"}
	}
	if !manages(principals, departmentID) {
		return "", &aclError{code: common.CodeForbidden, message: "the owner department must be one you manage"}
	}
	client, err := directory()
	if err != nil {
		return "", err
	}
	found, err := client.ResolvePrincipals(ctx, []phase1.PrincipalRef{{Type: phase1.PrincipalDepartment, ID: departmentID}})
	if err != nil {
		return "", err
	}
	if len(found) == 0 {
		return "", &aclError{code: common.CodeArgumentError, message: "unknown department " + departmentID}
	}
	return departmentID, nil
}

// aclState is what the grant audit compares: a resource's grant-related fields.
func aclState(tx *gorm.DB, kind, id string) (map[string]any, error) {
	var tags []string
	if err := tx.Model(&entity.ResourceGrant{}).Where("resource_kind = ? AND resource_id = ?", kind, id).
		Order("principal_tag").Pluck("principal_tag", &tags).Error; err != nil {
		return nil, err
	}
	state := map[string]any{"grants": strings.Join(tags, ",")}
	if kind == entity.GrantResourceDataset {
		var dataset entity.Knowledgebase
		if err := tx.Select("owner_department_id", "allowed_providers").Take(&dataset, "id = ?", id).Error; err != nil {
			return nil, err
		}
		owner := ""
		if dataset.OwnerDepartmentID != nil {
			owner = *dataset.OwnerDepartmentID
		}
		state["owner_department_id"], state["allowed_providers"] = owner, providerValue(dataset.AllowedProviders)
		return state, nil
	}
	var document entity.Document
	if err := tx.Select("acl_mode", "allowed_providers").Take(&document, "id = ?", id).Error; err != nil {
		return nil, err
	}
	providers := ""
	if document.AllowedProviders != nil {
		providers = *document.AllowedProviders
	}
	state["acl_mode"], state["allowed_providers"] = document.ACLMode, providers
	return state, nil
}

func replaceGrants(tx *gorm.DB, kind, id, createdBy string, tags []string) error {
	if err := tx.Where("resource_kind = ? AND resource_id = ?", kind, id).Delete(&entity.ResourceGrant{}).Error; err != nil {
		return err
	}
	for _, tag := range tags {
		grant := entity.ResourceGrant{ID: common.GenerateToken(), ResourceKind: kind, ResourceID: id, PrincipalTag: tag, CreatedBy: createdBy}
		if err := tx.Create(&grant).Error; err != nil {
			return err
		}
	}
	return nil
}

// GetDatasetACL returns a dataset's owner department, allowed providers and grants.
func (s *ACLService) GetDatasetACL(ctx context.Context, datasetID string) (*ACLView, common.ErrorCode, error) {
	if _, err := employeeAdmin(ctx); err != nil {
		code, err := fromErr(err)
		return nil, code, err
	}
	if err := requireManage(ctx, datasetID); err != nil {
		code, err := fromErr(err)
		return nil, code, err
	}
	view, err := s.datasetView(ctx, datasetID)
	if err != nil {
		code, err := fromErr(err)
		return nil, code, err
	}
	return view, common.CodeSuccess, nil
}

func (s *ACLService) datasetView(ctx context.Context, datasetID string) (*ACLView, error) {
	dataset, err := loadDataset(ctx, datasetID)
	if err != nil {
		return nil, err
	}
	tags, err := grantTags(ctx, entity.GrantResourceDataset, datasetID)
	if err != nil {
		return nil, err
	}
	if dataset.OwnerDepartmentID != nil && *dataset.OwnerDepartmentID != "" {
		tags = append(tags, phase1.Tag(phase1.PrincipalDepartment, *dataset.OwnerDepartmentID))
	}
	described, err := describe(ctx, tags)
	if err != nil {
		return nil, err
	}
	view := &ACLView{ResourceKind: entity.GrantResourceDataset, ResourceID: datasetID,
		AllowedProviders: splitProviders(providerValue(dataset.AllowedProviders)), Grants: described}
	if dataset.OwnerDepartmentID != nil && *dataset.OwnerDepartmentID != "" {
		owner := described[len(described)-1]
		view.OwnerDepartment = &owner
		view.Grants = described[:len(described)-1]
	}
	return view, nil
}

// UpdateDatasetACL changes a dataset's owner department, allowed providers or grants.
func (s *ACLService) UpdateDatasetACL(ctx context.Context, datasetID string, req UpdateACLRequest) (*ACLView, common.ErrorCode, error) {
	principals, err := employeeAdmin(ctx)
	if err == nil {
		err = requireManage(ctx, datasetID)
	}
	if err != nil {
		code, err := fromErr(err)
		return nil, code, err
	}
	if req.ACLMode != nil {
		return aclFail(common.CodeArgumentError, "acl_mode applies to documents, not datasets")
	}
	updates := map[string]any{}
	if req.OwnerDepartmentID != nil {
		owner, err := validateDepartment(ctx, principals, *req.OwnerDepartmentID)
		if err != nil {
			code, err := fromErr(err)
			return nil, code, err
		}
		updates["owner_department_id"] = owner
	}
	if req.AllowedProviders != nil {
		list, err := normalizeProviders(*req.AllowedProviders)
		if err != nil {
			code, err := fromErr(err)
			return nil, code, err
		}
		updates["allowed_providers"] = list
	}
	var tags []string
	if req.Grants != nil {
		current, err := grantTags(ctx, entity.GrantResourceDataset, datasetID)
		if err == nil {
			tags, err = validateGrants(ctx, principals, current, *req.Grants)
		}
		if err != nil {
			code, err := fromErr(err)
			return nil, code, err
		}
	}
	err = dao.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		before, err := aclState(tx, entity.GrantResourceDataset, datasetID)
		if err != nil {
			return err
		}
		if len(updates) > 0 {
			if err := tx.Model(&entity.Knowledgebase{}).Where("id = ?", datasetID).Updates(updates).Error; err != nil {
				return err
			}
		}
		if req.Grants != nil {
			if err := replaceGrants(tx, entity.GrantResourceDataset, datasetID, permission.UserIDFromContext(ctx), tags); err != nil {
				return err
			}
		}
		after, err := aclState(tx, entity.GrantResourceDataset, datasetID)
		if err != nil {
			return err
		}
		return recordGrantChange(ctx, tx, entity.GrantResourceDataset, datasetID, before, after)
	})
	if err == nil {
		var view *ACLView
		view, err = s.datasetView(ctx, datasetID)
		if err == nil {
			return view, common.CodeSuccess, nil
		}
	}
	code, err := fromErr(err)
	return nil, code, err
}

// GetDocumentACL returns a document's ACL mode, own providers and own grants.
func (s *ACLService) GetDocumentACL(ctx context.Context, documentID string) (*ACLView, common.ErrorCode, error) {
	document, err := s.manageableDocument(ctx, documentID)
	if err != nil {
		code, err := fromErr(err)
		return nil, code, err
	}
	view, err := s.documentView(ctx, document)
	if err != nil {
		code, err := fromErr(err)
		return nil, code, err
	}
	return view, common.CodeSuccess, nil
}

func (s *ACLService) manageableDocument(ctx context.Context, documentID string) (*entity.Document, error) {
	if _, err := employeeAdmin(ctx); err != nil {
		return nil, err
	}
	document, err := loadDocument(ctx, documentID)
	if err != nil {
		return nil, err
	}
	if err := requireManage(ctx, document.KbID); err != nil {
		return nil, err
	}
	return document, nil
}

func (s *ACLService) documentView(ctx context.Context, document *entity.Document) (*ACLView, error) {
	tags, err := grantTags(ctx, entity.GrantResourceDocument, document.ID)
	if err != nil {
		return nil, err
	}
	described, err := describe(ctx, tags)
	if err != nil {
		return nil, err
	}
	mode := document.ACLMode
	if mode == "" {
		mode = entity.ACLModeInherit
	}
	providers := []string{}
	if document.AllowedProviders != nil {
		providers = splitProviders(*document.AllowedProviders)
	}
	return &ACLView{ResourceKind: entity.GrantResourceDocument, ResourceID: document.ID, DatasetID: document.KbID,
		ACLMode: mode, AllowedProviders: providers, Grants: described}, nil
}

// UpdateDocumentACL changes whether a document inherits its dataset's grants,
// and its own providers and grants (used while it overrides).
func (s *ACLService) UpdateDocumentACL(ctx context.Context, documentID string, req UpdateACLRequest) (*ACLView, common.ErrorCode, error) {
	document, err := s.manageableDocument(ctx, documentID)
	if err != nil {
		code, err := fromErr(err)
		return nil, code, err
	}
	principals, _ := permission.PrincipalsFromContext(ctx)
	if req.OwnerDepartmentID != nil {
		return aclFail(common.CodeArgumentError, "owner_department_id applies to datasets, not documents")
	}
	updates := map[string]any{}
	if req.ACLMode != nil {
		switch *req.ACLMode {
		case entity.ACLModeInherit, entity.ACLModeOverride:
			updates["acl_mode"] = *req.ACLMode
		default:
			return aclFail(common.CodeArgumentError, "acl_mode must be %q or %q", entity.ACLModeInherit, entity.ACLModeOverride)
		}
	}
	if req.AllowedProviders != nil {
		list, err := normalizeProviders(*req.AllowedProviders)
		if err != nil {
			code, err := fromErr(err)
			return nil, code, err
		}
		updates["allowed_providers"] = list
	}
	var tags []string
	if req.Grants != nil {
		current, err := grantTags(ctx, entity.GrantResourceDocument, document.ID)
		if err == nil {
			tags, err = validateGrants(ctx, principals, current, *req.Grants)
		}
		if err != nil {
			code, err := fromErr(err)
			return nil, code, err
		}
	}
	err = dao.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		before, err := aclState(tx, entity.GrantResourceDocument, document.ID)
		if err != nil {
			return err
		}
		if len(updates) > 0 {
			if err := tx.Model(&entity.Document{}).Where("id = ?", document.ID).Updates(updates).Error; err != nil {
				return err
			}
		}
		if req.Grants != nil {
			if err := replaceGrants(tx, entity.GrantResourceDocument, document.ID, permission.UserIDFromContext(ctx), tags); err != nil {
				return err
			}
		}
		after, err := aclState(tx, entity.GrantResourceDocument, document.ID)
		if err != nil {
			return err
		}
		return recordGrantChange(ctx, tx, entity.GrantResourceDocument, document.ID, before, after)
	})
	if err == nil {
		document, err = loadDocument(ctx, document.ID)
	}
	if err == nil {
		var view *ACLView
		if view, err = s.documentView(ctx, document); err == nil {
			return view, common.CodeSuccess, nil
		}
	}
	code, err := fromErr(err)
	return nil, code, err
}

// SearchPrincipals finds users, groups and departments to grant to. Only
// admins may search; department admins are offered only the groups owned
// inside their managed departments.
func (s *ACLService) SearchPrincipals(ctx context.Context, q, principalType string, limit int) ([]ACLPrincipal, common.ErrorCode, error) {
	principals, err := employeeAdmin(ctx)
	if err == nil && !principals.SuperAdmin && len(principals.ManagedDepartmentIDs) == 0 {
		err = &aclError{code: common.CodeForbidden, message: "only admins manage grants"}
	}
	q = strings.TrimSpace(q)
	if err == nil && (q == "" || len([]rune(q)) > 100) {
		err = &aclError{code: common.CodeArgumentError, message: "q must be 1 to 100 characters"}
	}
	if err == nil && principalType != "" && phase1.Tag(principalType, "x") == "" {
		err = &aclError{code: common.CodeArgumentError, message: "type must be user, group or department"}
	}
	if limit <= 0 || limit > 50 {
		limit = 20
	}
	var found []phase1.Principal
	if err == nil {
		var client employeeIntrospector
		if client, err = directory(); err == nil {
			found, err = client.SearchPrincipals(ctx, q, principalType, limit, principals.EmployeeID)
		}
	}
	if err != nil {
		code, err := fromErr(err)
		return nil, code, err
	}
	out := make([]ACLPrincipal, 0, len(found))
	for _, principal := range found {
		if principal.Type == phase1.PrincipalGroup && !principals.SuperAdmin &&
			(principal.OwnerDepartmentID == nil || !manages(principals, *principal.OwnerDepartmentID)) {
			continue
		}
		out = append(out, ACLPrincipal{Type: principal.Type, ID: principal.ID, Name: principal.Name,
			Detail: principal.Detail, OwnerDepartmentID: principal.OwnerDepartmentID, Active: principal.Active})
	}
	return out, common.CodeSuccess, nil
}

// NewDatasetOwnership validates the owner department and providers given when
// an employee creates a dataset. Department admins must name a department they
// manage (otherwise nobody but super admins could manage the dataset); super
// admins may leave it empty. ohmyrag's own users keep the community behavior:
// no owner department, providers validated when given. An empty providers
// value means the default.
func NewDatasetOwnership(ctx context.Context, ownerDepartmentID *string, providers []string) (*string, string, common.ErrorCode, error) {
	list := entity.DefaultAllowedProviders
	if providers != nil {
		normalized, err := normalizeProviders(providers)
		if err != nil {
			code, err := fromErr(err)
			return nil, "", code, err
		}
		list = normalized
	}
	principals, employee := permission.PrincipalsFromContext(ctx)
	if !employee {
		if ownerDepartmentID != nil && strings.TrimSpace(*ownerDepartmentID) != "" {
			return nil, "", common.CodeArgumentError, fmt.Errorf("owner_department_id is set by company admins")
		}
		return nil, list, common.CodeSuccess, nil
	}
	if ownerDepartmentID == nil || strings.TrimSpace(*ownerDepartmentID) == "" {
		if principals.SuperAdmin {
			return nil, list, common.CodeSuccess, nil
		}
		return nil, "", common.CodeArgumentError, fmt.Errorf("owner_department_id is required: name a department you manage")
	}
	owner, err := validateDepartment(ctx, principals, *ownerDepartmentID)
	if err != nil {
		code, err := fromErr(err)
		return nil, "", code, err
	}
	return &owner, list, common.CodeSuccess, nil
}
