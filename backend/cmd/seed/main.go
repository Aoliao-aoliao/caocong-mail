package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/crypto/bcrypt"
)

const (
	adminUsername    = "admin"
	minPasswordRunes = 12
	maxPasswordBytes = 72 // bcrypt only accepts passwords up to 72 bytes.
)

func main() {
	dbURL := strings.TrimSpace(os.Getenv("DATABASE_URL"))
	if dbURL == "" {
		fatal("DATABASE_URL is required")
	}

	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dbURL)
	if err != nil {
		fatal("Error connecting to database:", err)
	}
	defer pool.Close()

	tx, err := pool.Begin(ctx)
	if err != nil {
		fatal("Failed to begin seed transaction:", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	// Serialize concurrent invocations so two first-time installs cannot both
	// pass the existence check and race to create the administrator.
	if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtext('caocongmail-seed-admin'))"); err != nil {
		fatal("Failed to lock administrator seed:", err)
	}

	var existingAdminID string
	err = tx.QueryRow(ctx, `
		SELECT id
		FROM users
		WHERE username=$1 AND provider='local' AND is_admin=true
	`, adminUsername).Scan(&existingAdminID)
	switch {
	case err == nil:
		if err := tx.Commit(ctx); err != nil {
			fatal("Failed to finish administrator check:", err)
		}
		fmt.Println("Administrator already exists; account, password and status were left unchanged. ID:", existingAdminID)
		return
	case !errors.Is(err, pgx.ErrNoRows):
		fatal("Failed to check existing administrator:", err)
	}

	var conflictingID string
	err = tx.QueryRow(ctx, "SELECT id FROM users WHERE username=$1", adminUsername).Scan(&conflictingID)
	switch {
	case err == nil:
		fatal("Refusing to promote the existing non-admin username 'admin'. Resolve the conflicting user first. ID:", conflictingID)
	case !errors.Is(err, pgx.ErrNoRows):
		fatal("Failed to check for conflicting administrator username:", err)
	}

	adminPassword := os.Getenv("ADMIN_PASSWORD")
	if err := validateAdminPassword(adminPassword); err != nil {
		fatal("ADMIN_PASSWORD is not strong enough:", err)
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(adminPassword), bcrypt.DefaultCost)
	if err != nil {
		fatal("Failed to hash administrator password:", err)
	}

	adminDomain := strings.TrimSpace(os.Getenv("MAIL_SERVER_HOSTNAME"))
	if adminDomain == "" {
		adminDomain = strings.TrimSpace(os.Getenv("SMTP_DOMAIN"))
	}
	if adminDomain == "" {
		adminDomain = "localhost"
	}
	adminAddress := adminUsername + "@" + adminDomain

	var adminID string
	err = tx.QueryRow(ctx, `
		INSERT INTO users (username, password_hash, provider, is_admin, is_active, level)
		VALUES ($1, $2, 'local', true, true, 99)
		RETURNING id
	`, adminUsername, string(hash)).Scan(&adminID)
	if err != nil {
		fatal("Failed to seed administrator:", err)
	}

	var mailboxID string
	err = tx.QueryRow(ctx, `
		INSERT INTO mailboxes (user_id, local_part, address, display_name, quota_mb)
		VALUES ($1, $2, $3, 'Administrator', 1024)
		RETURNING id
	`, adminID, adminUsername, adminAddress).Scan(&mailboxID)
	if err != nil {
		fatal("Failed to seed administrator mailbox:", err)
	}

	systemLabels := []struct {
		name  string
		color string
	}{
		{"个人", "#10b981"},
		{"垃圾邮件", "#ef4444"},
		{"工作", "#3b82f6"},
		{"已归档", "#8b5cf6"},
		{"重要", "#f59e0b"},
	}
	for _, label := range systemLabels {
		if _, err := tx.Exec(ctx, `
			INSERT INTO labels (user_id, name, color)
			VALUES ($1, $2, $3)
			ON CONFLICT (user_id, name) DO NOTHING
		`, adminID, label.name, label.color); err != nil {
			fatal("Failed to seed administrator labels:", err)
		}
	}

	if err := tx.Commit(ctx); err != nil {
		fatal("Failed to commit administrator seed:", err)
	}
	fmt.Println("Administrator and mailbox created successfully. ID:", adminID, "Mailbox ID:", mailboxID)
}

func validateAdminPassword(password string) error {
	if password == "" {
		return errors.New("ADMIN_PASSWORD is required when creating the administrator")
	}
	if password != strings.TrimSpace(password) {
		return errors.New("leading or trailing whitespace is not allowed")
	}
	if utf8.RuneCountInString(password) < minPasswordRunes {
		return fmt.Errorf("use at least %d characters", minPasswordRunes)
	}
	if len([]byte(password)) > maxPasswordBytes {
		return fmt.Errorf("use at most %d UTF-8 bytes", maxPasswordBytes)
	}

	var hasLower, hasUpper, hasDigit, hasSymbol bool
	for _, r := range password {
		switch {
		case unicode.IsLower(r):
			hasLower = true
		case unicode.IsUpper(r):
			hasUpper = true
		case unicode.IsDigit(r):
			hasDigit = true
		default:
			hasSymbol = true
		}
	}
	classes := 0
	for _, present := range []bool{hasLower, hasUpper, hasDigit, hasSymbol} {
		if present {
			classes++
		}
	}
	if classes < 3 {
		return errors.New("use at least three of lowercase letters, uppercase letters, numbers and symbols")
	}

	lower := strings.ToLower(password)
	if strings.Contains(lower, adminUsername) {
		return errors.New("the password must not contain the administrator username")
	}
	for _, weakFragment := range []string{"password", "changeme", "qwerty"} {
		if strings.Contains(lower, weakFragment) {
			return errors.New("choose a password that is not commonly used or documented")
		}
	}
	return nil
}

func fatal(values ...any) {
	fmt.Fprintln(os.Stderr, values...)
	os.Exit(1)
}
