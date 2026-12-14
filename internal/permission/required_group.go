package permission

import (
	"context"
	"strings"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"ragflow/internal/entity"
)

func groupIDs(principals Principals) []string {
	var ids []string
	for _, tag := range principals.Tags {
		raw, group := strings.CutPrefix(tag, "g:")
		if !group {
			continue
		}
		if id, err := uuid.Parse(raw); err == nil && id != uuid.Nil && id.String() == raw {
			ids = append(ids, raw)
		}
	}
	return ids
}

// RequireDatasetGroup constrains queries on knowledgebase before considering
// any grants, document overrides or manager privileges. Only canonical group
// tags from the trusted identity service match. Missing identity, an empty
// stored value, user/department tags and group names cannot unlock a dataset.
func RequireDatasetGroup(query *gorm.DB, principals Principals) *gorm.DB {
	ids := groupIDs(principals)
	if len(ids) == 0 {
		return query.Where("knowledgebase.required_group_id IS NULL")
	}
	return query.Where("(knowledgebase.required_group_id IS NULL OR knowledgebase.required_group_id IN ?)", ids)
}

// blockedDatasets is the complementary predicate for a shared source file.
// A single restricted link suffices. Status and discretionary grants must not
// expose a protected original through an inactive or less restricted copy.
func blockedDatasets(query *gorm.DB, principals Principals) *gorm.DB {
	blocked := query.Session(&gorm.Session{NewDB: true}).Table("knowledgebase AS gated_kb").Select("1").
		Where("gated_kb.required_group_id IS NOT NULL")
	if ids := groupIDs(principals); len(ids) > 0 {
		blocked = blocked.Where("gated_kb.required_group_id NOT IN ?", ids)
	}
	return blocked
}

func blockedSources(query *gorm.DB, principals Principals) *gorm.DB {
	return blockedDatasets(query, principals).
		Joins("JOIN document AS gated_doc ON gated_doc.kb_id = gated_kb.id").
		Joins("JOIN file2document AS gated_link ON gated_link.document_id = gated_doc.id")
}

func blockedDocumentLinks(query *gorm.DB, principals Principals) *gorm.DB {
	return blockedSources(query, principals).
		Joins("JOIN file2document AS current_link ON current_link.file_id = gated_link.file_id")
}

// RequireDocumentGroups also checks other documents backed by this file.
// The caller must still check the document's own dataset (including documents
// without a file link), grants and provider.
func RequireDocumentGroups(query *gorm.DB, principals Principals) *gorm.DB {
	denied := blockedDocumentLinks(query, principals).
		Where("current_link.document_id = document.id")
	return query.Where("NOT EXISTS (?)", denied)
}

// RequireIngestionGroups excludes protected history before paginating the
// task owner's view. Internal worker queries are unaffected.
func RequireIngestionGroups(query *gorm.DB, principals Principals) *gorm.DB {
	dataset := blockedDatasets(query, principals).Where("gated_kb.id = ingestion_task.dataset_id")
	source := blockedDocumentLinks(query, principals).
		Where("current_link.document_id = ingestion_task.document_id")
	return query.Where("NOT EXISTS (?) AND NOT EXISTS (?)", dataset, source)
}

// RequireFileGroups filters before counting, pagination or file ownership.
// Dataset folders have no file2document row. Match populated folders by
// child links even after a rename, and empty dataset folders by tenant/name.
func RequireFileGroups(query *gorm.DB, principals Principals) *gorm.DB {
	direct := blockedSources(query, principals).Where("gated_link.file_id = file.id")
	child := blockedSources(query, principals).
		Joins("JOIN file AS gated_child ON gated_child.id = gated_link.file_id").
		Where("gated_child.parent_id = file.id")
	folder := blockedDatasets(query, principals).
		Where("gated_kb.tenant_id = file.tenant_id AND gated_kb.name = file.name")
	return query.Where("NOT EXISTS (?)", direct).
		Where("(file.type <> ? OR file.source_type <> ? OR (NOT EXISTS (?) AND NOT EXISTS (?)))",
			"folder", string(entity.FileSourceKnowledgebase), child, folder)
}

// CheckFileGroups is an additional restriction for file operations whose
// existing owner and feature checks are independent of the resource checker.
func CheckFileGroups(ctx context.Context, db *gorm.DB, ids []string) error {
	p, _ := PrincipalsFromContext(ctx)
	return checkFileGroups(ctx, db, p, ids)
}

// CheckFileRelink never allows a replacement to remove a protected link,
// including when the user can currently read that dataset.
func CheckFileRelink(ctx context.Context, db *gorm.DB, ids []string) error {
	return checkFileGroups(ctx, db, Principals{}, ids)
}

func checkFileGroups(ctx context.Context, db *gorm.DB, p Principals, ids []string) error {
	ids = uniqueStringValues(ids)
	if len(ids) == 0 {
		return nil
	}
	rows := db.WithContext(ctx).Model(&entity.File{}).Where("file.id IN ?", ids)
	var count int64
	if err := RequireFileGroups(rows, p).Count(&count).Error; err != nil {
		return err
	}
	if count != int64(len(ids)) {
		return ErrResourceNotFound
	}
	return nil
}
