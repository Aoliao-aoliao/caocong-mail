package main

import (
	"context"
	"fmt"
	"os"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/crypto/bcrypt"
)

func main() {
	if len(os.Args) != 3 {
		fmt.Println("Usage: check-login <username> <password>")
		os.Exit(1)
	}

	dbURL := strings.TrimSpace(os.Getenv("DATABASE_URL"))
	if dbURL == "" {
		fmt.Println("DATABASE_URL is required")
		os.Exit(1)
	}

	username := strings.TrimSpace(os.Args[1])
	password := os.Args[2]
	if username == "" || password == "" {
		fmt.Println("username and password are required")
		os.Exit(1)
	}

	pool, err := pgxpool.New(context.Background(), dbURL)
	if err != nil {
		fmt.Println("Error connecting to database:", err)
		os.Exit(1)
	}
	defer pool.Close()

	var hash, provider string
	var isAdmin, isActive, totpEnabled bool
	err = pool.QueryRow(context.Background(), `
		SELECT password_hash, provider, is_admin, is_active, totp_enabled
		FROM users
		WHERE username=$1
	`, username).Scan(&hash, &provider, &isAdmin, &isActive, &totpEnabled)
	if err != nil {
		fmt.Println("User not found:", err)
		os.Exit(1)
	}

	if provider != "local" {
		fmt.Println("User provider is not local:", provider)
		os.Exit(1)
	}
	if !isActive {
		fmt.Println("User is disabled")
		os.Exit(1)
	}
	if err := bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)); err != nil {
		fmt.Println("Password check failed")
		os.Exit(1)
	}

	fmt.Printf("Password OK. admin=%v active=%v totp=%v\n", isAdmin, isActive, totpEnabled)
}
