//
// Copyright 2026 The ohmyrag Authors. All Rights Reserved.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package permission

// Company document grants for employees.
//
// A request carries Principals when the caller signed in with a company
// (phase1-server) employee token. For such requests datasets and documents are
// not governed by tenant visibility but by resource_grant:
//
//   - manage (every operation): super admins, and admins whose managed
//     departments include the dataset's owner_department_id;
//   - read: a grant matches one of the employee's tags. A document that
//     inherits (acl_mode "inherit") uses its dataset's grants; one that
//     overrides uses its own. A dataset is readable when its own grants match
//     or when one of its overriding documents is readable;
//   - nothing else, and never across tenants: only datasets in the employee's
//     tenant (the company tenant) are considered;
//   - when the passages go to a cloud model (WithModelProvider), a document is
//     readable only if that model is among its allowed providers (the
//     document's own list when it overrides, otherwise its dataset's). This
//     holds for managers too;
//   - management gives no read access there: super admins and department
//     admins need a matching grant like anyone else. Management pages, file
//     lists and grant editing (requests without a model) keep the manage
//     rights above. Raw files and folders are management-only: no model-bound
//     path opens them, and their check does not look at the model marker.
//
// Two paths enforce the same rule and must stay in step:
//   - databaseSource.GetResources shapes each dataset/document Resource for the
//     calling employee, so CheckResource, Scope, FilterResources and
//     ResolveAccess(es) all follow the grants;
//   - ohmyragPolicy.QueryScope turns the rule into SQL for dataset listings and
//     for the readable-document lists that scope every search.
//
// A dataset can additionally require membership in a specific employee group.
// This constraint applies before grants and management, including to native
// users (who have no employee groups).

import (
	"context"
	"slices"
	"strings"

	"gorm.io/gorm"

	"ragflow/internal/entity"
)

// grantOwnerPlaceholder stands in for the owner of a resource an employee does
// not manage: it never equals a user ID, so the owner path never matches.
const grantOwnerPlaceholder = "ohmyrag:grants"

var allResourceOperations = []Operation{
	OperationRead, OperationCreate, OperationUpdate, OperationDelete,
	OperationDeleteContent, OperationShare, OperationRun, OperationUse,
}

// ohmyragPolicy is the default policy: community rules, with company document
// grants for employee requests.
type ohmyragPolicy struct {
	*communityPolicy
}

// QueryScope answers dataset listings and per-dataset document lists for
// employees in SQL; everything else keeps the community behavior, whose
// fallback evaluates the employee-shaped resources one by one.
func (p *ohmyragPolicy) QueryScope(ctx context.Context, query ScopeQuery) (QueryScope, bool, error) {
	principals, employee := PrincipalsFromContext(ctx)
	source, ok := p.source.(*databaseSource)
	if !employee || !ok || source.db == nil || query.Entry != nil || query.Operation != OperationRead {
		return p.communityPolicy.QueryScope(ctx, query)
	}
	if strings.TrimSpace(UserIDFromContext(ctx)) == "" {
		return QueryScope{}, true, ErrUnauthenticated
	}
	tenantID := strings.TrimSpace(TenantIDFromContext(ctx))
	switch {
	case query.Kind == ResourceKindDataset && query.Parent.ID == "" && query.Parent.Kind == "":
		_, toModel := ModelProviderFromContext(ctx)
		return employeeDatasetReadScope(source.db, principals, tenantID, toModel), true, nil
	case query.Kind == ResourceKindDocument && query.Parent.Kind == ResourceKindDataset && strings.TrimSpace(query.Parent.ID) != "":
		provider, toModel := ModelProviderFromContext(ctx)
		scope := employeeDocumentReadScope(source.db, principals, tenantID, toModel).Intersect(QueryScope{apply: func(q *gorm.DB) *gorm.DB {
			return q.Where("document.kb_id = ?", strings.TrimSpace(query.Parent.ID))
		}})
		if toModel {
			scope = scope.Intersect(documentProviderScope(source.db, provider))
		}
		return scope, true, nil
	}
	return p.communityPolicy.QueryScope(ctx, query)
}

// orNone keeps `IN ?` well formed for an empty list (it then matches nothing).
func orNone(values []string) []string {
	if len(values) == 0 {
		return []string{""}
	}
	return values
}

// employeeDatasetReadScope limits a knowledgebase query to datasets the employee may read.
// For a model (toModel) management opens nothing: only the grant clauses count.
func employeeDatasetReadScope(db *gorm.DB, principals Principals, tenantID string, toModel bool) QueryScope {
	return QueryScope{apply: func(query *gorm.DB) *gorm.DB {
		query = query.Where("knowledgebase.status = ? AND knowledgebase.tenant_id = ?", string(entity.StatusValid), tenantID)
		query = RequireDatasetGroup(query, principals)
		if principals.SuperAdmin && !toModel {
			return query
		}
		datasetGrant := db.Model(&entity.ResourceGrant{}).Select("1").
			Where("resource_grant.resource_kind = ? AND resource_grant.resource_id = knowledgebase.id AND resource_grant.principal_tag IN ?",
				entity.GrantResourceDataset, orNone(principals.Tags))
		overridingDocument := RequireDocumentGroups(db.Table("document"), principals).Select("1").
			Joins("JOIN resource_grant AS document_grant ON document_grant.resource_kind = ? AND document_grant.resource_id = document.id",
				entity.GrantResourceDocument).
			Where("document.kb_id = knowledgebase.id AND document.acl_mode = ? AND document.status = ? AND document_grant.principal_tag IN ?",
				entity.ACLModeOverride, string(entity.StatusValid), orNone(principals.Tags))
		if toModel {
			return query.Where("(EXISTS (?) OR EXISTS (?))", datasetGrant, overridingDocument)
		}
		return query.Where("(knowledgebase.owner_department_id IN ? OR EXISTS (?) OR EXISTS (?))",
			orNone(principals.ManagedDepartmentIDs), datasetGrant, overridingDocument)
	}}
}

// ModelDatasetIDs returns just the datasets with a live document the current
// employee may send to this model. No names or descriptions go to discovery.
func ModelDatasetIDs(ctx context.Context, db *gorm.DB) ([]string, error) {
	p, employee := PrincipalsFromContext(ctx)
	provider, toModel := ModelProviderFromContext(ctx)
	tenant := TenantIDFromContext(ctx)
	if !employee || !toModel || tenant == "" || UserIDFromContext(ctx) == "" {
		return nil, ErrUnauthenticated
	}
	scope := employeeDocumentReadScope(db, p, tenant, true).Intersect(documentProviderScope(db, provider))
	var ids []string
	err := scope.Apply(db.WithContext(ctx).Table("document")).Distinct().Order("document.kb_id").Pluck("document.kb_id", &ids).Error
	return ids, err
}

// employeeDocumentReadScope limits documents to the employee's company and grants.
func employeeDocumentReadScope(db *gorm.DB, principals Principals, tenantID string, toModel bool) QueryScope {
	return QueryScope{apply: func(query *gorm.DB) *gorm.DB {
		dataset := db.Model(&entity.Knowledgebase{}).Select("1").
			Where("knowledgebase.id = document.kb_id AND knowledgebase.status = ? AND knowledgebase.tenant_id = ?",
				string(entity.StatusValid), tenantID)
		dataset = RequireDatasetGroup(dataset, principals)
		// Managers can find inactive rows in the management UI to restore them.
		// Never include those rows in a model-bound scope or a reader's list.
		if toModel {
			query = query.Where("document.status = ?", string(entity.StatusValid))
		}
		// Management gives no read access to a model: there only grants count.
		if toModel || !principals.SuperAdmin {
			grant := db.Model(&entity.ResourceGrant{}).Select("1").
				Where("resource_grant.principal_tag IN ? AND ("+
					"(document.acl_mode = ? AND resource_grant.resource_kind = ? AND resource_grant.resource_id = document.id) OR "+
					"(document.acl_mode <> ? AND resource_grant.resource_kind = ? AND resource_grant.resource_id = document.kb_id))",
					orNone(principals.Tags),
					entity.ACLModeOverride, entity.GrantResourceDocument,
					entity.ACLModeOverride, entity.GrantResourceDataset)
			if toModel {
				// The outer query already requires a valid document for a model.
				dataset = dataset.Where("EXISTS (?)", grant)
			} else {
				dataset = dataset.Where("(knowledgebase.owner_department_id IN ? OR (document.status = ? AND EXISTS (?)))",
					orNone(principals.ManagedDepartmentIDs), string(entity.StatusValid), grant)
			}
		}
		return RequireDocumentGroups(query, principals).Where("EXISTS (?)", dataset)
	}}
}

// providerMatch is a portable SQL test that a comma-separated provider list
// column contains provider (stored lists are lowercase without spaces).
func providerMatch(column, provider string) (string, []any) {
	return "(" + column + " = ? OR " + column + " LIKE ? OR " + column + " LIKE ? OR " + column + " LIKE ?)",
		[]any{provider, provider + ",%", "%," + provider, "%," + provider + ",%"}
}

// documentProviderScope limits a document query to documents whose effective
// allowed providers include provider. An unknown or empty provider matches nothing.
func documentProviderScope(db *gorm.DB, provider string) QueryScope {
	provider = strings.ToLower(strings.TrimSpace(provider))
	return QueryScope{apply: func(query *gorm.DB) *gorm.DB {
		if provider != "deepseek" && provider != "openai" {
			return query.Where("1 = 0")
		}
		ownSQL, ownArgs := providerMatch("document.allowed_providers", provider)
		datasetSQL, datasetArgs := providerMatch("provider_dataset.allowed_providers", provider)
		inherited := db.Table("knowledgebase AS provider_dataset").Select("1").
			Where("provider_dataset.id = document.kb_id AND "+datasetSQL, datasetArgs...)
		args := append([]any{entity.ACLModeOverride}, ownArgs...)
		args = append(args, entity.ACLModeOverride, inherited)
		return query.Where("((document.acl_mode = ? AND "+ownSQL+") OR (document.acl_mode <> ? AND EXISTS (?)))", args...)
	}}
}

// providerAllowed reports whether a comma-separated provider list contains provider.
func providerAllowed(list, provider string) bool {
	provider = strings.ToLower(strings.TrimSpace(provider))
	if provider != "deepseek" && provider != "openai" {
		return false
	}
	for _, item := range strings.Split(list, ",") {
		if strings.ToLower(strings.TrimSpace(item)) == provider {
			return true
		}
	}
	return false
}

// documentAllowsProvider applies the document's effective allowed providers.
func documentAllowsProvider(document *entity.Document, dataset *entity.Knowledgebase, provider string) bool {
	if document.ACLMode == entity.ACLModeOverride {
		return document.AllowedProviders != nil && providerAllowed(*document.AllowedProviders, provider)
	}
	return dataset.AllowedProviders != nil && providerAllowed(*dataset.AllowedProviders, provider)
}

// employeeGrantFacts is what one employee may do with a batch of datasets and documents.
type employeeGrantFacts struct {
	manages          map[string]bool // dataset ID -> employee manages it
	datasetGranted   map[string]bool // dataset ID -> a dataset grant matches
	overrideReadable map[string]bool // dataset ID -> one of its overriding documents is readable
	documentGranted  map[string]bool // document ID -> a document grant matches
}

func (s *databaseSource) loadEmployeeGrantFacts(ctx context.Context, principals Principals, tenantID string,
	datasetsByID map[string]*entity.Knowledgebase, documentsByID map[string]*entity.Document) (employeeGrantFacts, error) {
	facts := employeeGrantFacts{
		manages:          map[string]bool{},
		datasetGranted:   map[string]bool{},
		overrideReadable: map[string]bool{},
		documentGranted:  map[string]bool{},
	}
	datasetIDs := make([]string, 0, len(datasetsByID))
	for id, dataset := range datasetsByID {
		if dataset.TenantID != tenantID {
			continue
		}
		datasetIDs = append(datasetIDs, id)
		owner := ""
		if dataset.OwnerDepartmentID != nil {
			owner = strings.TrimSpace(*dataset.OwnerDepartmentID)
		}
		facts.manages[id] = principals.SuperAdmin || (owner != "" && slices.Contains(principals.ManagedDepartmentIDs, owner))
	}
	documentIDs := make([]string, 0, len(documentsByID))
	for id := range documentsByID {
		documentIDs = append(documentIDs, id)
	}
	if len(principals.Tags) == 0 || (len(datasetIDs) == 0 && len(documentIDs) == 0) {
		return facts, nil
	}

	var grants []entity.ResourceGrant
	if err := s.db.WithContext(ctx).Model(&entity.ResourceGrant{}).
		Select("resource_kind, resource_id").
		Where("principal_tag IN ? AND ((resource_kind = ? AND resource_id IN ?) OR (resource_kind = ? AND resource_id IN ?))",
			principals.Tags, entity.GrantResourceDataset, orNone(datasetIDs), entity.GrantResourceDocument, orNone(documentIDs)).
		Find(&grants).Error; err != nil {
		return facts, err
	}
	for _, grant := range grants {
		switch grant.ResourceKind {
		case entity.GrantResourceDataset:
			facts.datasetGranted[grant.ResourceID] = true
		case entity.GrantResourceDocument:
			facts.documentGranted[grant.ResourceID] = true
		}
	}

	if len(datasetIDs) > 0 {
		var readableVia []string
		if err := RequireDocumentGroups(s.db.WithContext(ctx).Table("document"), principals).
			Joins("JOIN resource_grant ON resource_grant.resource_kind = ? AND resource_grant.resource_id = document.id", entity.GrantResourceDocument).
			Where("document.kb_id IN ? AND document.acl_mode = ? AND document.status = ? AND resource_grant.principal_tag IN ?",
				datasetIDs, entity.ACLModeOverride, string(entity.StatusValid), principals.Tags).
			Distinct().Pluck("document.kb_id", &readableVia).Error; err != nil {
			return facts, err
		}
		for _, id := range readableVia {
			facts.overrideReadable[id] = true
		}
	}
	return facts, nil
}

// shapeForEmployee rewrites dataset, document and file resources so the
// community evaluation grants the calling employee exactly what the company
// grants allow. Other resource kinds are left as they are.
func (s *databaseSource) shapeForEmployee(ctx context.Context, principals Principals, resources []Resource,
	datasetsByID map[string]*entity.Knowledgebase, documentsByID map[string]*entity.Document,
	fileDatasetIDs map[string][]string, linkedDatasetsByID map[string]*entity.Knowledgebase) ([]Resource, error) {
	userID := strings.TrimSpace(UserIDFromContext(ctx))
	tenantID := strings.TrimSpace(TenantIDFromContext(ctx))
	facts, err := s.loadEmployeeGrantFacts(ctx, principals, tenantID, datasetsByID, documentsByID)
	if err != nil {
		return nil, err
	}
	// Passages for a model follow grants only: management does not make a
	// dataset or document readable there.
	provider, toModel := ModelProviderFromContext(ctx)
	for i, resource := range resources {
		switch resource.Ref.Kind {
		case ResourceKindDataset:
			id := resource.Ref.ID
			resources[i] = employeeResource(resource, userID, facts.manages[id] && !toModel,
				facts.datasetGranted[id] || facts.overrideReadable[id])
		case ResourceKindDocument:
			document := documentsByID[resource.Ref.ID]
			if document == nil {
				continue
			}
			dataset := datasetsByID[document.KbID]
			if dataset == nil || dataset.TenantID != tenantID {
				resources[i] = employeeResource(resource, userID, false, false)
				continue
			}
			active := document.Status != nil && *document.Status == string(entity.StatusValid)
			if (!active && (toModel || !facts.manages[document.KbID])) ||
				(toModel && !documentAllowsProvider(document, dataset, provider)) {
				resources[i] = employeeResource(resource, userID, false, false)
				continue
			}
			readable := facts.datasetGranted[document.KbID]
			if document.ACLMode == entity.ACLModeOverride {
				readable = facts.documentGranted[document.ID]
			}
			resources[i] = employeeResource(resource, userID, facts.manages[document.KbID] && !toModel, readable)
		case ResourceKindFile, ResourceKindFolder:
			linked := fileDatasetIDs[resource.Ref.ID]
			if len(linked) == 0 {
				// Not part of any dataset: a personal file. Keep its own owner,
				// but never the tenant-wide share (every employee is a tenant member).
				resources[i].SharedWithTenantIDs = nil
				if resource.Visibility == VisibilityShared && len(resources[i].SharedWithUserIDs) == 0 {
					resources[i].Visibility = VisibilityPrivate
				}
				continue
			}
			// The raw file of a dataset document holds every passage of it, so
			// it follows the dataset, not who uploaded it: only employees who
			// manage one of the linked datasets may open it (readers use the
			// document APIs, which follow the grants).
			manages := false
			for _, datasetID := range linked {
				if dataset := linkedDatasetsByID[datasetID]; dataset != nil && dataset.TenantID == tenantID {
					owner := ""
					if dataset.OwnerDepartmentID != nil {
						owner = strings.TrimSpace(*dataset.OwnerDepartmentID)
					}
					if principals.SuperAdmin || (owner != "" && slices.Contains(principals.ManagedDepartmentIDs, owner)) {
						manages = true
						break
					}
				}
			}
			shaped := resource
			shaped.SharedWithUserIDs, shaped.SharedWithTenantIDs = nil, nil
			shaped.Visibility = VisibilityPrivate
			if manages {
				shaped.OwnerUserID = userID
			} else {
				shaped.OwnerUserID = grantOwnerPlaceholder
			}
			resources[i] = shaped
		}
	}
	return resources, nil
}

// readerOperations are what a grant gives: read the resource and use it in a
// search (ohmyrag requires "use" on every searched dataset). Searches are still
// scoped to readable documents; whole-dataset operations need manage rights.
var readerOperations = []Operation{OperationRead, OperationUse}

// employeeResource expresses one employee's rights over a dataset or document
// in the community model: owner (manage), shared reader, or private to nobody
// the employee can be.
func employeeResource(resource Resource, userID string, manages, readable bool) Resource {
	shaped := Resource{
		Ref:               resource.Ref,
		TenantID:          resource.TenantID,
		CreatedBy:         resource.CreatedBy,
		TenantRequirement: TenantMember,
		Active:            resource.Active,
		OwnerUserID:       grantOwnerPlaceholder,
		Visibility:        VisibilityPrivate,
		OwnerOperations:   []Operation{OperationRead},
	}
	switch {
	case manages:
		shaped.OwnerUserID = userID
		shaped.OwnerOperations = allResourceOperations
	case readable:
		shaped.Visibility = VisibilityShared
		shaped.SharedWithUserIDs = []string{userID}
		shaped.OwnerOperations = readerOperations
	}
	return shaped
}
