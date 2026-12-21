package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/fiber/v2/middleware/compress"
	"github.com/gofiber/fiber/v2/middleware/cors"
	"github.com/gofiber/fiber/v2/middleware/recover"
	"github.com/joho/godotenv"
	"github.com/redis/go-redis/v9"
	"github.com/rs/zerolog"
	"github.com/rs/zerolog/log"

	v1 "github.com/nodemail/backend/internal/api/v1"
	"github.com/nodemail/backend/internal/cryptu"
	"github.com/nodemail/backend/internal/database"
	nmimap "github.com/nodemail/backend/internal/imap"
	mid "github.com/nodemail/backend/internal/middleware"
	nmpop3 "github.com/nodemail/backend/internal/pop3"
	"github.com/nodemail/backend/internal/settingsecret"
	nmsmtp "github.com/nodemail/backend/internal/smtp"
	"github.com/nodemail/backend/internal/tasks"
	"github.com/nodemail/backend/internal/tlsconfig"
	"github.com/nodemail/backend/internal/usersecret"
	"github.com/nodemail/backend/internal/weburl"
)

func main() {
	_ = godotenv.Load()

	zerolog.TimeFieldFormat = zerolog.TimeFormatUnix
	isProduction := strings.EqualFold(strings.TrimSpace(os.Getenv("ENV")), "production")
	if !isProduction {
		log.Logger = log.Output(zerolog.ConsoleWriter{Out: os.Stderr, TimeFormat: time.RFC3339})
	}

	if err := cryptu.ValidateKey(); err != nil {
		if isProduction {
			log.Fatal().Err(err).Msg("Invalid SENDCHANNEL_KEK_HEX: production requires exactly 32 random bytes encoded as 64 hexadecimal characters")
		}
		log.Warn().Err(err).Msg("Invalid SENDCHANNEL_KEK_HEX: local development may store new credentials in plaintext")
	}

	db, err := database.Connect(os.Getenv("DATABASE_URL"))
	if err != nil {
		log.Fatal().Err(err).Msg("Failed to connect to database")
	}
	defer db.Close()

	if err := database.Migrate(db); err != nil {
		log.Fatal().Err(err).Msg("Database migration failed")
	}
	settingsecret.MigrateLegacy(context.Background(), db)
	usersecret.MigrateLegacyImageHostAPIKeys(context.Background(), db)

	tlsconfig.InitManager(db)

	var rdb *redis.Client
	if redisUrl := os.Getenv("REDIS_URL"); redisUrl != "" {
		opt, err := redis.ParseURL(redisUrl)
		if err == nil {
			rdb = redis.NewClient(opt)
			defer rdb.Close()
		} else {
			log.Warn().Err(err).Msg("Invalid REDIS_URL")
		}
	}

	trustedProxies := strings.Split(getEnv("TRUSTED_PROXIES", "127.0.0.1,::1,10.0.0.0/8,172.16.0.0/12,192.168.0.0/16"), ",")
	for i := range trustedProxies {
		trustedProxies[i] = strings.TrimSpace(trustedProxies[i])
	}
	app := fiber.New(fiber.Config{
		// The bundled nginx overwrites this private header with one validated
		// client address. X-Forwarded-For may contain attacker-controlled
		// entries when proxies append to an existing header.
		ProxyHeader:             "X-CaoCong-Client-IP",
		EnableIPValidation:      true,
		EnableTrustedProxyCheck: true,
		TrustedProxies:          trustedProxies,
		AppName:                 "CaoCong Mail",
		ReadTimeout:             60 * time.Second,
		WriteTimeout:            60 * time.Second,
		ErrorHandler:            errorHandler,
		BodyLimit:               50 * 1024 * 1024,
	})

	app.Use(recover.New())
	app.Use(compress.New())
	app.Use(cors.New(cors.Config{
		AllowOrigins:     corsOrigin(),
		AllowHeaders:     "Origin, Content-Type, Accept, Authorization, X-API-Key",
		AllowMethods:     "GET, POST, PUT, PATCH, DELETE, OPTIONS",
		AllowCredentials: true,
	}))
	app.Use(mid.RequestLogger())

	v1.Register(app, db, rdb)

	app.Get("/health", func(c *fiber.Ctx) error {
		return c.JSON(fiber.Map{"status": "ok", "service": "CaoCong Mail"})
	})

	var smtpSrv *nmsmtp.Server
	var imapSrv *nmimap.Server
	var pop3Srv *nmpop3.Server
	if getEnv("SMTP_ENABLED", "true") != "false" {
		smtpSrv = nmsmtp.New(db)
		go func() {
			if err := smtpSrv.Start(); err != nil {
				log.Error().Err(err).Msg("SMTP server error")
			}
		}()
	}
	if getEnv("IMAP_ENABLED", "true") != "false" {
		imapSrv = nmimap.New(db)
		go func() {
			if err := imapSrv.Start(); err != nil {
				log.Error().Err(err).Msg("IMAP server error")
			}
		}()
	}
	if getEnv("POP3_ENABLED", "true") != "false" {
		pop3Srv = nmpop3.New(db)
		go func() {
			if err := pop3Srv.Start(); err != nil {
				log.Error().Err(err).Msg("POP3 server error")
			}
		}()
	}

	tasks.StartCleanupDaemon(db)
	tasks.StartOAuthSyncDaemon(db)
	tasks.StartBillingDaemon(db)

	port := getEnv("PORT", "8080")
	go func() {
		if err := app.Listen(fmt.Sprintf(":%s", port)); err != nil {
			log.Fatal().Err(err).Msg("Server error")
		}
	}()
	log.Info().Str("port", port).Msg("CaoCong Mail server started")

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit
	log.Info().Msg("Shutting down...")
	if smtpSrv != nil {
		smtpSrv.Close()
	}
	if imapSrv != nil {
		imapSrv.Close()
	}
	if pop3Srv != nil {
		pop3Srv.Close()
	}
	if err := app.Shutdown(); err != nil {
		log.Error().Err(err).Msg("Shutdown error")
	}
}

func errorHandler(c *fiber.Ctx, err error) error {
	code := fiber.StatusInternalServerError
	msg := "Internal Server Error"
	if e, ok := err.(*fiber.Error); ok {
		code = e.Code
		msg = e.Message
	}
	return c.Status(code).JSON(fiber.Map{"error": msg})
}

// corsOrigin is the browser origin the SPA is served from. FRONTEND_URL may
// carry the app's base path, which is not valid in an Origin header.
func corsOrigin() string {
	if o := weburl.Origin(); o != "" {
		return o
	}
	return "http://localhost:5173"
}

func getEnv(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}
