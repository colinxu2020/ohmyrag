package migration

import (
	"context"

	"gorm.io/gorm"
)

func init() {
	register("Require optional employee group membership for a dataset", addRequiredDatasetGroup)
}

type datasetWithRequiredGroup struct {
	RequiredGroupID *string `gorm:"column:required_group_id;size:36"`
}

func (datasetWithRequiredGroup) TableName() string { return "knowledgebase" }

func addRequiredDatasetGroup(ctx context.Context, db *gorm.DB) error {
	m := db.WithContext(ctx).Migrator()
	model := &datasetWithRequiredGroup{}
	if m.HasColumn(model, "RequiredGroupID") {
		return nil
	}
	return m.AddColumn(model, "RequiredGroupID")
}
