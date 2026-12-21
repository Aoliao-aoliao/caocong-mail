package tasks

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/rs/zerolog/log"

	"github.com/nodemail/backend/internal/auth"
)

const oauthSyncInterval = 30 * time.Minute

func StartOAuthSyncDaemon(db *pgxpool.Pool) {
	go func() {
		svc := auth.NewService(db, nil)
		runOAuthSyncOnce(svc)

		ticker := time.NewTicker(oauthSyncInterval)
		defer ticker.Stop()
		for range ticker.C {
			runOAuthSyncOnce(svc)
		}
	}()
	log.Info().Dur("interval", oauthSyncInterval).Msg("OAuth profile sync daemon started")
}

func runOAuthSyncOnce(svc *auth.Service) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	if err := svc.SyncOAuthBindings(ctx); err != nil {
		log.Warn().Err(err).Msg("OAuth profile sync pass failed")
	}
}
