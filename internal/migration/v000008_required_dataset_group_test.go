package migration

import "testing"

func TestRequiredDatasetGroupUpgrade(t *testing.T) {
	db := openMigrationTestDB(t)
	for _, stmt := range []string{"CREATE TABLE knowledgebase(id TEXT PRIMARY KEY)", "INSERT INTO knowledgebase(id) VALUES ('old')"} {
		if err := db.Exec(stmt).Error; err != nil {
			t.Fatal(err)
		}
	}
	if err := addRequiredDatasetGroup(t.Context(), db); err != nil {
		t.Fatal(err)
	}
	var count int64
	if err := db.Table("knowledgebase").Where("required_group_id IS NULL").Count(&count).Error; err != nil || count != 1 {
		t.Fatalf("previous datasets: %d %v", count, err)
	}
	const group = "11111111-1111-4111-8111-111111111111"
	if err := db.Exec("UPDATE knowledgebase SET required_group_id=?", group).Error; err != nil {
		t.Fatal(err)
	}
	if err := addRequiredDatasetGroup(t.Context(), db); err != nil {
		t.Fatal(err)
	}
	if err := db.Table("knowledgebase").Where("required_group_id=?", group).Count(&count).Error; err != nil || count != 1 {
		t.Fatalf("retry lost group: %d %v", count, err)
	}
}
