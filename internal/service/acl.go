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
	"crypto/sha256"
	"encoding/json"
	stderrors "errors"
	"fmt"
	"slices"
	"sort"
	"strings"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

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

// ACLPolicy pairs readers and model destinations. A document overrides both together.
type ACLPolicy struct {
	Grants           []ACLPrincipal `json:"grants"`
	AllowedProviders []string       `json:"allowed_providers"`
}

// ACLView is a dataset's or a document's grants.
type ACLView struct {
	Name             string     `json:"name"`
	Status           string     `json:"status"`
	Revision         string     `json:"revision"`
	Effective        ACLPolicy  `json:"effective"`
	Inherited        *ACLPolicy `json:"inherited,omitempty"`
	NamesUnavailable bool       `json:"names_unavailable,omitempty"`
	ResourceKind     string     `json:"resource_kind"`
	ResourceID       string     `json:"resource_id"`
	// This dataset prerequisite is independent of grants and cannot be edited here.
	DatasetGroupRequired bool   `json:"dataset_group_required"`
	DatasetGroupName     string `json:"dataset_group_name,omitempty"`
	// A shared source can require membership in other groups too.
	SourceGroupRequired bool `json:"source_group_required,omitempty"`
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
	Revision          string      `json:"revision,omitempty"`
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
	refusal *GrantRefusal
}

func (e *aclError) Error() string { return e.message }

// GrantRefusal identifies a submitted reader, never a directory record.
type GrantRefusal struct {
	ACLGrant
	Reason string `json:"reason"`
}

func RejectedGrant(err error) *GrantRefusal {
	var failure *aclError
	if stderrors.As(err, &failure) {
		return failure.refusal
	}
	return nil
}

func aclFail(code common.ErrorCode, format string, args ...any) (*ACLView, common.ErrorCode, error) {
	return nil, code, &aclError{code: code, message: fmt.Sprintf(format, args...)}
}

// fromErr maps permission, directory and database errors to a response code.
func fromErr(err error) (common.ErrorCode, error) {
	var aclErr *aclError
	switch {
	case stderrors.As(err, &aclErr):
		return aclErr.code, err
	case stderrors.Is(err, gorm.ErrRecordNotFound):
		return common.CodeNotFound, permission.ErrResourceNotFound
	case permissionresponse.IsPermissionError(err):
		return permissionresponse.Normalize(err)
	case stderrors.Is(err, phase1.ErrUnavailable), stderrors.Is(err, ErrEmployeeAuthDisabled):
		return common.CodeServerError, fmt.Errorf("identity service unavailable")
	case stderrors.Is(err, phase1.ErrAdminRequired), stderrors.Is(err, phase1.ErrInvalidToken):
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
	for i, tag := range tags {
		principal, ok := byTag[tag]
		rejected := func(code common.ErrorCode, reason, message string) error {
			return &aclError{code: code, message: message + tag, refusal: &GrantRefusal{
				ACLGrant: ACLGrant{Type: refs[i].Type, ID: refs[i].ID}, Reason: reason,
			}}
		}
		switch {
		case !ok:
			return nil, rejected(common.CodeArgumentError, "unknown_principal", "unknown principal ")
		case principal.Type == phase1.PrincipalUser && !principal.Active:
			return nil, rejected(common.CodeArgumentError, "disabled_user", "disabled user ")
		case principal.Type == phase1.PrincipalGroup && !slices.Contains(current, tag) && !principals.SuperAdmin &&
			(principal.OwnerDepartmentID == nil || !manages(principals, *principal.OwnerDepartmentID)):
			return nil, rejected(common.CodeForbidden, "group_out_of_scope", "granting to a group outside your admin scope needs a super admin: ")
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

// aclSnapshot holds only fields that affect access. Its revision also covers
// the parent, so an editor never saves a stale preview after a dataset change.
type aclSnapshot struct {
	RequiredGroupID                                              *string `json:",omitempty"`
	SourceGroupRequired                                          bool    `json:",omitempty"`
	Name, Status, DatasetName                                    string
	Kind, ID, DatasetID, Owner, Mode, Providers, ParentProviders string
	Tags, ParentTags                                             []string
}

func (s aclSnapshot) revision() string {
	// The snapshot contains only JSON-serializable fields.
	encoded, err := json.Marshal(s)
	if err != nil {
		panic(err)
	}
	return fmt.Sprintf("%x", sha256.Sum256(encoded))
}

func (s aclSnapshot) auditFields() map[string]any {
	fields := map[string]any{"grants": strings.Join(s.Tags, ","), "allowed_providers": s.Providers}
	if s.Kind == entity.GrantResourceDocument {
		fields["acl_mode"] = s.Mode
	} else {
		fields["owner_department_id"] = s.Owner
	}
	return fields
}

// readACL checks management in the same transaction as the read. For
// writes, lock the document first, then the dataset, like physical deletion.
// Under repeatable read, no plain SELECT may create a snapshot before both
// locks are held. In particular, do not pre-read the document’s dataset ID.
func readACL(ctx context.Context, tx *gorm.DB, kind, id string, lock bool) (aclSnapshot, error) {
	s := aclSnapshot{Kind: kind, ID: id, DatasetID: id}
	if _, err := employeeAdmin(ctx); err != nil {
		return s, err
	}
	query := func() *gorm.DB {
		if lock {
			return tx.Clauses(clause.Locking{Strength: "UPDATE"})
		}
		return tx
	}
	var doc entity.Document
	if kind == entity.GrantResourceDocument {
		if err := query().Select("id", "kb_id", "name", "status", "acl_mode", "allowed_providers").Take(&doc, "id = ?", id).Error; err != nil {
			return s, err
		}
		s.DatasetID = doc.KbID
	}
	var dataset entity.Knowledgebase
	if err := query().Select("id", "name", "status", "owner_department_id", "allowed_providers", "required_group_id").Take(&dataset, "id = ? AND status = ? AND tenant_id = ?", s.DatasetID, string(entity.StatusValid), permission.TenantIDFromContext(ctx)).Error; err != nil {
		return s, err
	}
	s.RequiredGroupID = dataset.RequiredGroupID
	s.Name, s.Status, s.DatasetName = dataset.Name, *dataset.Status, dataset.Name
	if err := permission.NewDatabaseChecker(tx).CheckResource(ctx, permission.ResourceRef{Kind: permission.ResourceKindDataset, ID: s.DatasetID}, permission.OperationShare); err != nil {
		return s, err
	}
	if kind == entity.GrantResourceDocument {
		p, _ := permission.PrincipalsFromContext(ctx)
		documents := tx.Model(&entity.Document{}).Where("document.id = ?", id)
		if err := permission.RequireDocumentGroups(documents, p).Select("id").Take(&entity.Document{}).Error; err != nil {
			return s, err
		}
		// After checking this manager's access, ask whether the dataset's own
		// group would suffice. Do not reveal the other datasets or groups.
		var datasetOnly permission.Principals
		if s.RequiredGroupID != nil {
			datasetOnly.Tags = []string{phase1.Tag(phase1.PrincipalGroup, *s.RequiredGroupID)}
		}
		var count int64
		source := tx.Model(&entity.Document{}).Where("document.id = ?", id)
		if err := permission.RequireDocumentGroups(source, datasetOnly).Count(&count).Error; err != nil {
			return s, err
		}
		s.SourceGroupRequired = count == 0
	}
	if dataset.OwnerDepartmentID != nil {
		s.Owner = *dataset.OwnerDepartmentID
	}
	s.Providers = providerValue(dataset.AllowedProviders)
	tags := func(kind, id string, out *[]string) error {
		return tx.Model(&entity.ResourceGrant{}).Where("resource_kind = ? AND resource_id = ?", kind, id).Order("principal_tag").Pluck("principal_tag", out).Error
	}
	if kind == entity.GrantResourceDocument {
		s.Name, s.Status = "", ""
		if doc.Name != nil {
			s.Name = *doc.Name
		}
		if doc.Status != nil {
			s.Status = *doc.Status
		}
		s.Mode = doc.ACLMode
		s.ParentProviders = s.Providers
		s.Providers = providerValue(doc.AllowedProviders)
		if err := tags(entity.GrantResourceDataset, s.DatasetID, &s.ParentTags); err != nil {
			return s, err
		}
	}
	err := tags(kind, id, &s.Tags)
	return s, err
}

func aclForEdit(ctx context.Context, kind, id string) (s aclSnapshot, err error) {
	err = dao.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var e error
		s, e = readACL(ctx, tx, kind, id, false)
		return e
	})
	return s, err
}

// Names are presentation data. After a successful write the directory can
// become unavailable; return the committed IDs instead of reporting a failed save.
func (s aclSnapshot) view(ctx context.Context) (*ACLView, error) {
	tags := slices.Concat(s.Tags, s.ParentTags)
	if s.RequiredGroupID != nil {
		tags = append(tags, phase1.Tag(phase1.PrincipalGroup, *s.RequiredGroupID))
	}
	if s.Owner != "" {
		tags = append(tags, phase1.Tag(phase1.PrincipalDepartment, s.Owner))
	}
	labels, err := describe(ctx, tags)
	unavailable := err != nil
	if unavailable {
		labels = make([]ACLPrincipal, 0, len(tags))
		for _, tag := range tags {
			kind, id, ok := phase1.ParseTag(tag)
			if !ok {
				return nil, fmt.Errorf("invalid grant in database")
			}
			labels = append(labels, ACLPrincipal{Type: kind, ID: id})
		}
	}
	if len(labels) != len(tags) {
		return nil, fmt.Errorf("invalid grant in database")
	}
	view := &ACLView{
		Name: s.Name, Status: s.Status, Revision: s.revision(),
		DatasetGroupRequired: s.RequiredGroupID != nil,
		SourceGroupRequired:  s.SourceGroupRequired,
		ResourceKind:         s.Kind, ResourceID: s.ID, ACLMode: s.Mode,
		Grants: labels[:len(s.Tags)], AllowedProviders: splitProviders(s.Providers), NamesUnavailable: unavailable,
	}
	if s.Owner != "" {
		view.OwnerDepartment = &labels[len(labels)-1]
	}
	if s.RequiredGroupID != nil {
		group := labels[len(s.Tags)+len(s.ParentTags)]
		p, _ := permission.PrincipalsFromContext(ctx)
		if group.Active && (p.SuperAdmin || (group.OwnerDepartmentID != nil && manages(p, *group.OwnerDepartmentID))) {
			view.DatasetGroupName = group.Name
		}
	}
	view.Effective = ACLPolicy{Grants: view.Grants, AllowedProviders: view.AllowedProviders}
	if s.Kind == entity.GrantResourceDocument {
		view.DatasetID = s.DatasetID
		view.Inherited = &ACLPolicy{Grants: labels[len(s.Tags) : len(s.Tags)+len(s.ParentTags)], AllowedProviders: splitProviders(s.ParentProviders)}
		if s.Mode == entity.ACLModeInherit {
			view.Effective = *view.Inherited
		}
	}
	return view, nil
}

func aclResult(ctx context.Context, s aclSnapshot, err error) (*ACLView, common.ErrorCode, error) {
	if err == nil {
		var view *ACLView
		view, err = s.view(ctx)
		if err == nil {
			return view, common.CodeSuccess, nil
		}
	}
	code, err := fromErr(err)
	return nil, code, err
}

func (s *ACLService) GetDatasetACL(ctx context.Context, id string) (*ACLView, common.ErrorCode, error) {
	a, err := aclForEdit(ctx, entity.GrantResourceDataset, id)
	return aclResult(ctx, a, err)
}

func (s *ACLService) GetDocumentACL(ctx context.Context, id string) (*ACLView, common.ErrorCode, error) {
	a, err := aclForEdit(ctx, entity.GrantResourceDocument, id)
	return aclResult(ctx, a, err)
}

func (s *ACLService) UpdateDatasetACL(ctx context.Context, id string, req UpdateACLRequest) (*ACLView, common.ErrorCode, error) {
	return updateACL(ctx, entity.GrantResourceDataset, id, req)
}
func (s *ACLService) UpdateDocumentACL(ctx context.Context, id string, req UpdateACLRequest) (*ACLView, common.ErrorCode, error) {
	return updateACL(ctx, entity.GrantResourceDocument, id, req)
}

func updateACL(ctx context.Context, kind, id string, req UpdateACLRequest) (*ACLView, common.ErrorCode, error) {
	principals, err := employeeAdmin(ctx)
	if err != nil {
		return aclResult(ctx, aclSnapshot{}, err)
	}
	original, err := aclForEdit(ctx, kind, id)
	if err != nil {
		return aclResult(ctx, original, err)
	}
	conflict := &aclError{code: common.CodeConflict, message: "access settings changed; reload before saving"}
	if req.Revision != "" && req.Revision != original.revision() {
		return aclResult(ctx, original, conflict)
	}
	updates := map[string]any{}
	var model any = &entity.Knowledgebase{}
	if kind == entity.GrantResourceDataset {
		if req.ACLMode != nil {
			return aclFail(common.CodeArgumentError, "acl_mode applies to documents only")
		}
		if req.OwnerDepartmentID != nil {
			owner, err := validateDepartment(ctx, principals, *req.OwnerDepartmentID)
			if err != nil {
				return aclResult(ctx, original, err)
			}
			updates["owner_department_id"] = owner
		}
	} else {
		model = &entity.Document{}
		if req.OwnerDepartmentID != nil {
			return aclFail(common.CodeArgumentError, "owner_department_id applies to datasets only")
		}
		mode := original.Mode
		if req.ACLMode != nil {
			mode = *req.ACLMode
			if mode != entity.ACLModeInherit && mode != entity.ACLModeOverride {
				return aclFail(common.CodeArgumentError, "invalid acl_mode")
			}
			updates["acl_mode"] = mode
		}
		if mode == entity.ACLModeInherit {
			if req.Grants != nil || req.AllowedProviders != nil {
				return aclFail(common.CodeArgumentError, "choose override before assigning document grants or model destinations")
			}
			if req.ACLMode != nil {
				// Inherited documents must not hide a second policy that can later reappear.
				req.Grants = &[]ACLGrant{}
				updates["allowed_providers"] = nil
			}
		} else if original.Mode == entity.ACLModeInherit {
			if req.Grants == nil {
				req.Grants = &[]ACLGrant{}
			}
			if req.AllowedProviders == nil {
				req.AllowedProviders = &[]string{}
			}
		}
	}
	if req.AllowedProviders != nil {
		list, err := normalizeProviders(*req.AllowedProviders)
		if err != nil {
			return aclResult(ctx, original, err)
		}
		updates["allowed_providers"] = list
	}
	var tags []string
	if req.Grants != nil {
		current := original.Tags
		if original.Mode == entity.ACLModeInherit {
			current = nil
		}
		tags, err = validateGrants(ctx, principals, current, *req.Grants)
		if err != nil {
			return aclResult(ctx, original, err)
		}
	}
	// Revalidate the actor after directory lookups, before acquiring row locks.
	if _, bound := ctx.Value(employeeRecheckKey{}).(func(context.Context) error); bound {
		if err = RecheckEmployee(ctx); err != nil {
			return aclResult(ctx, original, err)
		}
	}
	// All remote lookups have finished. A concurrent ACL edit (including a
	// transfer of ownership) invalidates the validated snapshot.
	var after aclSnapshot
	err = dao.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		before, err := readACL(ctx, tx, kind, id, true)
		if err != nil {
			return err
		}
		if before.revision() != original.revision() {
			return conflict
		}
		if len(updates) > 0 {
			if err = tx.Model(model).Where("id = ?", id).Updates(updates).Error; err != nil {
				return err
			}
		}
		if req.Grants != nil && !slices.Equal(tags, before.Tags) {
			if err = replaceGrants(tx, kind, id, permission.UserIDFromContext(ctx), tags); err != nil {
				return err
			}
		}
		after, err = readACL(ctx, tx, kind, id, false)
		if err != nil {
			return err
		}
		return recordGrantChange(ctx, tx, kind, id, before.auditFields(), after.auditFields())
	})
	return aclResult(ctx, after, err)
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

// ACLResource is a row in the management picker. Never return storage or content here.
type ACLResource struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Mode   string `json:"acl_mode,omitempty"`
	Status string `json:"status"`
}
type ACLResources struct {
	Items []ACLResource `json:"items"`
	More  bool          `json:"more"`
}

// ListACLResources lists only managed datasets, or the documents of one managed
// dataset, including inactive documents which its manager can restore.
func ListACLResources(ctx context.Context, datasetID, q string, page int) (*ACLResources, common.ErrorCode, error) {
	p, err := employeeAdmin(ctx)
	if err != nil || (!p.SuperAdmin && len(p.ManagedDepartmentIDs) == 0) {
		return nil, common.CodeForbidden, permission.ErrPermissionDenied
	}
	if page < 1 || page > 1000000 || len([]rune(q)) > 100 {
		return nil, common.CodeArgumentError, fmt.Errorf("invalid page or search")
	}
	datasets := dao.DB.WithContext(ctx).Model(&entity.Knowledgebase{}).Where("tenant_id = ? AND status = ?", permission.TenantIDFromContext(ctx), string(entity.StatusValid))
	datasets = permission.RequireDatasetGroup(datasets, p)
	if !p.SuperAdmin {
		datasets = datasets.Where("owner_department_id IN ?", p.ManagedDepartmentIDs)
	}
	var query *gorm.DB
	if datasetID == "" {
		query = datasets.Select("id, name, status")
	} else {
		query = dao.DB.WithContext(ctx).Model(&entity.Document{}).Select("id, name, status, acl_mode AS mode").
			Where("kb_id IN (?)", datasets.Select("id").Where("id = ?", datasetID))
		query = permission.RequireDocumentGroups(query, p)
	}
	if q = strings.TrimSpace(q); q != "" {
		literal := strings.NewReplacer("!", "!!", "_", "!_", "%", "!%").Replace(strings.ToLower(q))
		query = query.Where("LOWER(name) LIKE ? ESCAPE '!'", "%"+literal+"%")
	}
	const size = 50
	pageData := &ACLResources{Items: []ACLResource{}}
	if err := query.Order("name,id").Offset((page - 1) * size).Limit(size + 1).Scan(&pageData.Items).Error; err != nil {
		return nil, common.CodeServerError, err
	}
	if len(pageData.Items) > size {
		pageData.Items = pageData.Items[:size]
		pageData.More = true
	}
	return pageData, common.CodeSuccess, nil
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
