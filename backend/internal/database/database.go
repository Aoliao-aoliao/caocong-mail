package database

import (
	"context"
	"fmt"
	"os"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/rs/zerolog/log"
)

// DB is a type alias for pgxpool.Pool
type DB = pgxpool.Pool

// Connect establishes a pooled connection to PostgreSQL
func Connect(dsn string) (*DB, error) {
	if dsn == "" {
		dsn = fmt.Sprintf(
			"postgres://%s:%s@%s:%s/%s?sslmode=%s",
			getEnv("DB_USER", "nodemail"),
			getEnv("DB_PASS", "nodemail"),
			getEnv("DB_HOST", "localhost"),
			getEnv("DB_PORT", "5432"),
			getEnv("DB_NAME", "nodemail"),
			getEnv("DB_SSLMODE", "disable"),
		)
	}

	pool, err := pgxpool.New(context.Background(), dsn)
	if err != nil {
		return nil, err
	}

	if err = pool.Ping(context.Background()); err != nil {
		return nil, fmt.Errorf("DB ping failed: %w", err)
	}

	log.Info().Msg("Database connected")
	return pool, nil
}

// Migrate runs SQL migration files from the db/migrations directory
func Migrate(db *DB) error {
	ctx := context.Background()
	// Create migrations tracking table
	_, err := db.Exec(ctx, `
		CREATE TABLE IF NOT EXISTS schema_migrations (
			version VARCHAR(255) PRIMARY KEY,
			applied_at TIMESTAMPTZ DEFAULT NOW()
		)
	`)
	if err != nil {
		return fmt.Errorf("create migrations table: %w", err)
	}

	// Read migration files from filesystem
	migrationsDir := "db/migrations"
	entries, err := os.ReadDir(migrationsDir)
	if err != nil {
		log.Warn().Str("dir", migrationsDir).Msg("No migrations directory, skipping")
		return nil
	}

	// Get already applied migrations
	rows, err := db.Query(ctx, `SELECT version FROM schema_migrations ORDER BY version`)
	if err != nil {
		return fmt.Errorf("read applied migrations: %w", err)
	}
	applied := map[string]bool{}
	for rows.Next() {
		var v string
		if err := rows.Scan(&v); err != nil {
			rows.Close()
			return fmt.Errorf("scan applied migration: %w", err)
		}
		applied[v] = true
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return fmt.Errorf("iterate applied migrations: %w", err)
	}

	// Legacy installs ran the first SQL files through PostgreSQL's
	// docker-entrypoint-initdb.d hook before the application created
	// schema_migrations. Detect the exact schema objects created by those files
	// and backfill only their missing markers. Requiring an existing later
	// migration prevents a genuinely empty database from being baselined.
	legacyBaselines := []struct {
		name     string
		checkSQL string
	}{
		{"001_init.sql", `SELECT to_regclass('public.users') IS NOT NULL`},
		{"002_add_image_api_key.sql", `SELECT EXISTS (
			SELECT 1 FROM information_schema.columns
			WHERE table_schema='public' AND table_name='users' AND column_name='image_host_api_key'
		)`},
	}
	if len(applied) > 0 {
		for _, baseline := range legacyBaselines {
			if applied[baseline.name] {
				continue
			}
			var alreadyApplied bool
			if err := db.QueryRow(ctx, baseline.checkSQL).Scan(&alreadyApplied); err != nil {
				return fmt.Errorf("detect legacy migration %s: %w", baseline.name, err)
			}
			if !alreadyApplied {
				continue
			}
			if _, err := db.Exec(ctx,
				`INSERT INTO schema_migrations (version) VALUES ($1) ON CONFLICT DO NOTHING`, baseline.name); err != nil {
				return fmt.Errorf("record legacy migration %s: %w", baseline.name, err)
			}
			applied[baseline.name] = true
			log.Info().Str("migration", baseline.name).Msg("Recorded legacy migration baseline")
		}
	}

	for _, entry := range entries {
		name := entry.Name()
		if applied[name] {
			continue
		}

		content, err := os.ReadFile(fmt.Sprintf("%s/%s", migrationsDir, name))
		if err != nil {
			return fmt.Errorf("read migration %s: %w", name, err)
		}

		tx, err := db.Begin(ctx)
		if err != nil {
			return fmt.Errorf("begin migration %s: %w", name, err)
		}
		if _, err := tx.Exec(ctx, string(content)); err != nil {
			_ = tx.Rollback(ctx)
			return fmt.Errorf("apply migration %s: %w", name, err)
		}
		if _, err := tx.Exec(ctx,
			`INSERT INTO schema_migrations (version) VALUES ($1) ON CONFLICT DO NOTHING`, name); err != nil {
			_ = tx.Rollback(ctx)
			return fmt.Errorf("record migration %s: %w", name, err)
		}
		if err := tx.Commit(ctx); err != nil {
			return fmt.Errorf("commit migration %s: %w", name, err)
		}
		log.Info().Str("migration", name).Msg("Applied migration")
	}

	return nil
}

func getEnv(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}
