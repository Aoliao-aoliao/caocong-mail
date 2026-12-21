package v1

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"github.com/pashagolub/pgxmock/v4"
)

func TestDecodeStrictShareRequestRejectsMalformedShape(t *testing.T) {
	for _, body := range []string{
		`{"mailboxId":"x","granteeId":"y","permission":"write"}`,
		`{"mailboxId":"x","granteeId":"y","allowedTags":"not-an-array"}`,
		`{"mailboxId":"x"} {"granteeId":"y"}`,
		strings.Repeat("x", maxShareRequestBytes+1),
	} {
		var req createShareRequest
		if err := decodeStrictShareRequest([]byte(body), &req); err == nil {
			t.Fatalf("malformed request unexpectedly accepted: %.80q", body)
		}
	}
}

func TestNormalizeShareScopeAcceptsFrontendContract(t *testing.T) {
	folderID := uuid.NewString()
	tagID := uuid.NewString()
	scope, err := normalizeShareScope(shareScopeInput{
		AllowedFolders: &shareAllowedFolders{
			System: []string{"INBOX", "flagged"},
			Custom: []string{folderID},
		},
		AllowedTags: []string{tagID},
	})
	if err != nil {
		t.Fatalf("valid frontend scope rejected: %v", err)
	}
	if got := scope.AllowedFolders.System; len(got) != 2 || got[0] != "inbox" || got[1] != "flagged" {
		t.Fatalf("system folders normalized to %#v", got)
	}
	encoded, err := encodeShareScope(scope)
	if err != nil || encoded == nil {
		t.Fatalf("scope encoding failed: %v", err)
	}
	var roundTrip shareScopeInput
	if err := json.Unmarshal([]byte(*encoded), &roundTrip); err != nil {
		t.Fatalf("encoded scope is invalid JSON: %v", err)
	}
	if roundTrip.AllowedFolders.Custom[0] != folderID || roundTrip.AllowedTags[0] != tagID {
		t.Fatalf("scope round trip changed IDs: %#v", roundTrip)
	}
}

func TestNormalizeShareScopeRejectsInvalidOrDuplicateEntries(t *testing.T) {
	id := uuid.NewString()
	tests := []shareScopeInput{
		{AllowedFolders: &shareAllowedFolders{System: []string{"inbox", "everything"}}},
		{AllowedFolders: &shareAllowedFolders{Custom: []string{"not-a-uuid"}}},
		{AllowedTags: []string{id, id}},
		{AllowedTags: make([]string, maxShareScopeItems+1)},
	}
	for i, scope := range tests {
		if _, err := normalizeShareScope(scope); err == nil {
			t.Fatalf("invalid scope %d unexpectedly accepted", i)
		}
	}
}

func TestEmptyShareScopeMeansUnrestricted(t *testing.T) {
	normalized, err := normalizeShareScope(shareScopeInput{})
	if err != nil {
		t.Fatal(err)
	}
	encoded, err := encodeShareScope(normalized)
	if err != nil {
		t.Fatal(err)
	}
	if encoded != nil {
		t.Fatalf("empty scope encoded as %q, want SQL NULL", *encoded)
	}
}

func TestCanonicalShareID(t *testing.T) {
	id := uuid.New()
	got, err := canonicalShareID(strings.ToUpper(id.String()))
	if err != nil || got != id.String() {
		t.Fatalf("canonicalShareID() = %q, %v", got, err)
	}
	if _, err := canonicalShareID("not-an-id"); err == nil {
		t.Fatal("invalid share id unexpectedly accepted")
	}
}

func TestAcceptRequiresShareForCurrentRecipient(t *testing.T) {
	mock, err := pgxmock.NewPool()
	if err != nil {
		t.Fatal(err)
	}
	defer mock.Close()
	shareID, userID := uuid.NewString(), uuid.NewString()
	mock.ExpectQuery(`SELECT EXISTS\(`).
		WithArgs(shareID, userID).
		WillReturnRows(pgxmock.NewRows([]string{"exists"}).AddRow(false))

	handler := &SharingHandler{db: mock}
	app := fiber.New()
	app.Post("/sharing/:id/accept", func(c *fiber.Ctx) error {
		c.Locals("user_id", userID)
		return handler.Accept(c)
	})
	response, err := app.Test(httptest.NewRequest(http.MethodPost, "/sharing/"+shareID+"/accept", nil), -1)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusNotFound {
		t.Fatalf("Accept status = %d, want 404", response.StatusCode)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestValidateShareScopeRejectsFolderOutsideMailbox(t *testing.T) {
	mock, err := pgxmock.NewPool()
	if err != nil {
		t.Fatal(err)
	}
	defer mock.Close()
	mailboxID, ownerID, folderID := uuid.NewString(), uuid.NewString(), uuid.NewString()
	mock.ExpectQuery(`(?s)SELECT COUNT\(\*\) FROM folders.*mailbox_id=\$1`).
		WithArgs(mailboxID, []string{folderID}).
		WillReturnRows(pgxmock.NewRows([]string{"count"}).AddRow(0))

	err = validateShareScopeReferences(context.Background(), mock, mailboxID, ownerID, shareScopeInput{
		AllowedFolders: &shareAllowedFolders{Custom: []string{folderID}},
	})
	var fiberErr *fiber.Error
	if !errors.As(err, &fiberErr) || fiberErr.Code != http.StatusBadRequest {
		t.Fatalf("scope reference validation error = %v, want HTTP 400", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
