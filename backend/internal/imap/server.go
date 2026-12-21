package imap

import (
	"os"
	"time"

	imapserver "github.com/emersion/go-imap/server"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/nodemail/backend/internal/tlsconfig"
	"github.com/rs/zerolog/log"
)

// imapDebugLogger wraps zerolog to implement io.Writer for go-imap debug output.
type imapDebugLogger struct{}

func (l imapDebugLogger) Write(p []byte) (n int, err error) {
	log.Debug().Str("proto", "imap").Msg(string(p))
	return len(p), nil
}

type Server struct {
	plain *imapserver.Server
	tls   *imapserver.Server
}

func New(db *pgxpool.Pool) *Server {
	backend := &Backend{db: db}
	makeServer := func() *imapserver.Server {
		s := imapserver.New(backend)
		s.AllowInsecureAuth = getEnv("IMAP_ALLOW_INSECURE_AUTH", "false") == "true"
		s.AutoLogout = 30 * time.Minute
		s.TLSConfig = tlsconfig.GlobalManager.GetTLSConfig()
		if getEnv("IMAP_DEBUG", "false") == "true" {
			s.Debug = imapDebugLogger{}
		}
		return s
	}

	plain := makeServer()
	plain.Addr = getEnv("IMAP_ADDR", ":143")

	tlsSrv := makeServer()
	tlsSrv.Addr = getEnv("IMAPS_ADDR", ":993")

	return &Server{plain: plain, tls: tlsSrv}
}

func (s *Server) Start() error {
	if s.tls != nil && s.tls.TLSConfig != nil && getEnv("IMAPS_ENABLED", "true") != "false" {
		go func() {
			log.Info().Str("addr", s.tls.Addr).Msg("IMAPS server starting")
			if err := s.tls.ListenAndServeTLS(); err != nil {
				log.Error().Err(err).Msg("IMAPS server error")
			}
		}()
	}
	log.Info().Str("addr", s.plain.Addr).Msg("IMAP server starting")
	return s.plain.ListenAndServe()
}

func (s *Server) Close() {
	if s.plain != nil {
		_ = s.plain.Close()
	}
	if s.tls != nil {
		_ = s.tls.Close()
	}
}

func getEnv(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}
