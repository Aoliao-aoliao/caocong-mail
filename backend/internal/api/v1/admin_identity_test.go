package v1

import (
	"fmt"
	"testing"
	"time"

	"github.com/google/uuid"
	pgxmock "github.com/pashagolub/pgxmock/v4"
)

func TestAdminOAuthBindingsKeepEachNodeLocTierWithItsUser(t *testing.T) {
	mock, err := pgxmock.NewPool()
	if err != nil {
		t.Fatalf("pgxmock.NewPool() error = %v", err)
	}
	defer mock.Close()

	userIDs := make([]uuid.UUID, 5)
	rows := pgxmock.NewRows([]string{
		"id", "user_id", "provider", "external_id", "external_account_name",
		"external_display_name", "external_level_code", "previous_level", "created_at", "updated_at",
	})
	now := time.Now().UTC().Truncate(time.Microsecond)
	for level := 0; level <= 4; level++ {
		userIDs[level] = uuid.New()
		rows.AddRow(uuid.New(), userIDs[level], "nodeloc", fmt.Sprintf("node-%d", level),
			fmt.Sprintf("member%d", level), "", fmt.Sprintf("tl%d", level), nil, now, now)
	}
	mock.ExpectQuery(`FROM oauth_account_bindings`).
		WithArgs(userIDs).
		WillReturnRows(rows)

	bindingsByUser, err := loadAdminOAuthBindings(t.Context(), mock, userIDs)
	if err != nil {
		t.Fatalf("loadAdminOAuthBindings() error = %v", err)
	}
	for level, userID := range userIDs {
		bindings := bindingsByUser[userID]
		if len(bindings) != 1 {
			t.Fatalf("user %s has %d bindings, want 1", userID, len(bindings))
		}
		want := fmt.Sprintf("tl%d", level)
		if got := bindings[0].ExternalLevelCode; got != want {
			t.Fatalf("user %s external level = %q, want %q", userID, got, want)
		}
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("database expectations were not met: %v", err)
	}
}
