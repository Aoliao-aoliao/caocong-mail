package smtp

import (
	"os"
	"time"

	gosmtp "github.com/emersion/go-smtp"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/nodemail/backend/internal/tlsconfig"
	"github.com/rs/zerolog/log"
)

// Server wraps both inbound SMTP and authenticated SMTP submission listeners.
type Server struct {
	inbound    *gosmtp.Server
	submission *gosmtp.Server
	db         *pgxpool.Pool
}

// New creates SMTP servers for inbound delivery and client submission.
func New(db *pgxpool.Pool) *Server {
	s := &Server{db: db}
	tlsCfg := tlsconfig.GlobalManager.GetTLSConfig()

	inboundBackend := &smtpBackend{db: db, submission: false}
	inbound := gosmtp.NewServer(inboundBackend)
	inbound.Addr = getEnv("SMTP_ADDR", ":25")
	inbound.Domain = getEnv("SMTP_DOMAIN", "localhost")
	inbound.ReadTimeout = 30 * time.Second
	inbound.WriteTimeout = 30 * time.Second
	inbound.MaxMessageBytes = 25 * 1024 * 1024
	inbound.MaxRecipients = 100
	inbound.AllowInsecureAuth = false
	inbound.TLSConfig = tlsCfg

	submissionBackend := &smtpBackend{db: db, submission: true}
	submission := gosmtp.NewServer(submissionBackend)
	submission.Addr = getEnv("SMTP_SUBMISSION_ADDR", ":587")
	submission.Domain = getEnv("SMTP_DOMAIN", "localhost")
	submission.ReadTimeout = 30 * time.Second
	submission.WriteTimeout = 30 * time.Second
	submission.MaxMessageBytes = 25 * 1024 * 1024
	submission.MaxRecipients = 100
	submission.AllowInsecureAuth = getEnv("SMTP_SUBMISSION_ALLOW_INSECURE", "false") == "true"
	submission.TLSConfig = tlsCfg

	s.inbound = inbound
	s.submission = submission
	return s
}

// Start starts submission in the background, then blocks on inbound SMTP.
func (s *Server) Start() error {
	if s.submission != nil && getEnv("SMTP_SUBMISSION_ENABLED", "true") != "false" {
		go func() {
			log.Info().Str("addr", s.submission.Addr).Str("domain", s.submission.Domain).Msg("SMTP submission server starting")
			if err := s.submission.ListenAndServe(); err != nil {
				log.Error().Err(err).Msg("SMTP submission server error")
			}
		}()
	}
	log.Info().Str("addr", s.inbound.Addr).Str("domain", s.inbound.Domain).Msg("SMTP inbound server starting")
	return s.inbound.ListenAndServe()
}

// Close shuts both listeners down gracefully.
func (s *Server) Close() {
	if s.inbound != nil {
		if err := s.inbound.Close(); err != nil {
			log.Error().Err(err).Msg("SMTP inbound server close error")
		}
	}
	if s.submission != nil {
		if err := s.submission.Close(); err != nil {
			log.Error().Err(err).Msg("SMTP submission server close error")
		}
	}
}

func getEnv(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}
