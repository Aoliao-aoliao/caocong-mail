package userquota

import (
	"testing"

	"github.com/pashagolub/pgxmock/v4"
)

func TestUsedBytesIncludesMailQuarantineAndAttachmentStorage(t *testing.T) {
	mock, err := pgxmock.NewPool()
	if err != nil {
		t.Fatal(err)
	}
	defer mock.Close()
	mock.ExpectQuery(`SELECT[\s\S]*SUM\(m.size_bytes\)[\s\S]*SUM\(bm.raw_size\)[\s\S]*SUM\(a.size_bytes\)`).
		WithArgs("user-1").
		WillReturnRows(pgxmock.NewRows([]string{"used"}).AddRow(int64(4096)))

	got, err := UsedBytes(t.Context(), mock, "user-1")
	if err != nil {
		t.Fatal(err)
	}
	if got != 4096 {
		t.Fatalf("UsedBytes() = %d, want 4096", got)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
