package dao

import (
	"context"
	"regexp"
	"testing"
	"time"

	"ragflow/internal/entity"
)

func sqliteTestPtr[T any](v T) *T { return &v }

func TestGetMembersByTenantIDOnSQLite(t *testing.T) {
	db := newSQLiteTestDB(t)
	ctx := context.Background()
	for _, model := range []interface{}{&entity.User{}, &entity.UserTenant{}} {
		if err := db.AutoMigrate(model); err != nil {
			t.Fatalf("migrate %T: %v", model, err)
		}
	}

	now := time.Now().Local().Truncate(time.Second)
	user := &entity.User{
		ID:              "member0000000000000000000000001",
		Nickname:        "member",
		Email:           "member@example.invalid",
		IsAuthenticated: "1",
		IsActive:        "1",
		IsAnonymous:     "0",
	}
	user.UpdateDate = &now
	if err := db.Create(user).Error; err != nil {
		t.Fatalf("seed user: %v", err)
	}
	membership := &entity.UserTenant{
		ID:       "membership000000000000000000001",
		UserID:   user.ID,
		TenantID: "tenant0000000000000000000000001",
		Role:     "member",
		Status:   sqliteTestPtr("1"),
	}
	if err := db.Create(membership).Error; err != nil {
		t.Fatalf("seed membership: %v", err)
	}

	members, err := NewUserTenantDAO().GetMembersByTenantID(ctx, db, membership.TenantID)
	if err != nil {
		t.Fatalf("GetMembersByTenantID: %v", err)
	}
	if len(members) != 1 {
		t.Fatalf("members = %d, want 1", len(members))
	}
	if members[0].Nickname != "member" {
		t.Fatalf("nickname = %q", members[0].Nickname)
	}
	if !regexp.MustCompile(`^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}$`).MatchString(members[0].UpdateDate) {
		t.Fatalf("update_date = %q, want YYYY-MM-DDTHH:MM:SS", members[0].UpdateDate)
	}
}
