package v1

import (
	"errors"
	"testing"

	"github.com/gofiber/fiber/v2"
	"github.com/pashagolub/pgxmock/v4"
)

func TestGuardAttachmentDriverSwitchAllowsUnchangedDriver(t *testing.T) {
	mock, err := pgxmock.NewPool()
	if err != nil {
		t.Fatal(err)
	}
	defer mock.Close()
	mock.ExpectBegin()
	mock.ExpectQuery(`SELECT COALESCE\(value #>> '\{\}', ''\)`).
		WillReturnRows(pgxmock.NewRows([]string{"driver"}).AddRow("local"))
	mock.ExpectRollback()

	tx, err := mock.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if err := guardAttachmentDriverSwitch(t.Context(), tx, "local", "LOCAL"); err != nil {
		t.Fatalf("unchanged driver rejected: %v", err)
	}
	if err := tx.Rollback(t.Context()); err != nil {
		t.Fatal(err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestGuardAttachmentDriverSwitchRejectsStoredAttachments(t *testing.T) {
	mock, err := pgxmock.NewPool()
	if err != nil {
		t.Fatal(err)
	}
	defer mock.Close()
	mock.ExpectBegin()
	mock.ExpectQuery(`SELECT COALESCE\(value #>> '\{\}', ''\)`).
		WillReturnRows(pgxmock.NewRows([]string{"driver"}).AddRow("local"))
	mock.ExpectExec(`LOCK TABLE attachments IN SHARE MODE`).
		WillReturnResult(pgxmock.NewResult("LOCK TABLE", 0))
	mock.ExpectQuery(`SELECT EXISTS`).
		WillReturnRows(pgxmock.NewRows([]string{"exists"}).AddRow(true))
	mock.ExpectRollback()

	tx, err := mock.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	err = guardAttachmentDriverSwitch(t.Context(), tx, "local", "s3")
	var fiberErr *fiber.Error
	if !errors.As(err, &fiberErr) || fiberErr.Code != fiber.StatusConflict {
		t.Fatalf("error = %v, want Fiber 409", err)
	}
	if err := tx.Rollback(t.Context()); err != nil {
		t.Fatal(err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestGuardAttachmentDriverSwitchAllowsEmptyStorage(t *testing.T) {
	mock, err := pgxmock.NewPool()
	if err != nil {
		t.Fatal(err)
	}
	defer mock.Close()
	mock.ExpectBegin()
	mock.ExpectQuery(`SELECT COALESCE\(value #>> '\{\}', ''\)`).
		WillReturnRows(pgxmock.NewRows([]string{"driver"}).AddRow("local"))
	mock.ExpectExec(`LOCK TABLE attachments IN SHARE MODE`).
		WillReturnResult(pgxmock.NewResult("LOCK TABLE", 0))
	mock.ExpectQuery(`SELECT EXISTS`).
		WillReturnRows(pgxmock.NewRows([]string{"exists"}).AddRow(false))
	mock.ExpectRollback()

	tx, err := mock.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if err := guardAttachmentDriverSwitch(t.Context(), tx, "local", "s3"); err != nil {
		t.Fatalf("empty storage rejected: %v", err)
	}
	if err := tx.Rollback(t.Context()); err != nil {
		t.Fatal(err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
