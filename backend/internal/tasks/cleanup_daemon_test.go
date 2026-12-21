package tasks

import (
	"testing"
	"time"

	pgxmock "github.com/pashagolub/pgxmock/v4"
)

func TestDeleteExpiredQuarantineRowsSkipsActiveReleases(t *testing.T) {
	mock, err := pgxmock.NewPool()
	if err != nil {
		t.Fatal(err)
	}
	defer mock.Close()

	cutoff := time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC)
	mock.ExpectExec(`(?s)DELETE FROM blocked_mails.*received_at < \$1.*status <> 'releasing'`).
		WithArgs(cutoff).
		WillReturnResult(pgxmock.NewResult("DELETE", 2))

	affected, err := deleteExpiredQuarantineRows(t.Context(), mock, cutoff)
	if err != nil {
		t.Fatalf("deleteExpiredQuarantineRows() error = %v", err)
	}
	if affected != 2 {
		t.Fatalf("deleteExpiredQuarantineRows() affected = %d, want 2", affected)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("database expectations were not met: %v", err)
	}
}
