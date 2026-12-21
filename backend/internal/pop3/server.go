package pop3

import (
	"bufio"
	"context"
	"crypto/tls"
	"fmt"
	"net"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/nodemail/backend/internal/clientproto"
	"github.com/nodemail/backend/internal/tlsconfig"
	"github.com/rs/zerolog/log"
)

type Server struct {
	db       *pgxpool.Pool
	connGate chan struct{}
}

func New(db *pgxpool.Pool) *Server {
	return &Server{
		db:       db,
		connGate: make(chan struct{}, getEnvInt("POP3_MAX_CONNECTIONS", 200)),
	}
}

func (s *Server) Start() error {
	if tlsconfig.GlobalManager.GetTLSConfig() != nil && getEnv("POP3S_ENABLED", "true") != "false" {
		go s.serveTLS(getEnv("POP3S_ADDR", ":995"))
	}
	return s.serve(getEnv("POP3_ADDR", ":110"))
}

func (s *Server) Close() {}

func (s *Server) serve(addr string) error {
	log.Info().Str("addr", addr).Msg("POP3 server starting")
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return err
	}
	for {
		conn, err := ln.Accept()
		if err != nil {
			return err
		}
		s.acceptConn(conn)
	}
}

func (s *Server) serveTLS(addr string) {
	log.Info().Str("addr", addr).Msg("POP3S server starting")
	ln, err := tls.Listen("tcp", addr, tlsconfig.GlobalManager.GetTLSConfig())
	if err != nil {
		log.Error().Err(err).Msg("POP3S listen failed")
		return
	}
	for {
		conn, err := ln.Accept()
		if err != nil {
			log.Error().Err(err).Msg("POP3S accept failed")
			return
		}
		s.acceptConn(conn)
	}
}

func (s *Server) acceptConn(conn net.Conn) {
	select {
	case s.connGate <- struct{}{}:
		go func() {
			defer func() { <-s.connGate }()
			s.handleConn(conn)
		}()
	default:
		_ = conn.Close()
	}
}

func (s *Server) handleConn(conn net.Conn) {
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(10 * time.Minute))
	rw := bufio.NewReadWriter(bufio.NewReader(conn), bufio.NewWriter(conn))
	writeLine(rw, "+OK CaoCong Mail POP3 ready")

	remoteAddr := ""
	if conn.RemoteAddr() != nil {
		remoteAddr = conn.RemoteAddr().String()
	}
	var username string
	var auth *clientproto.MailboxAuth
	var messages []clientproto.MailMessage
	deleted := map[int]bool{}
	failedAuth := 0
	rateLimit := 0

	for {
		line, err := rw.ReadString('\n')
		if err != nil {
			return
		}
		if len(line) > 2048 {
			writeLine(rw, "-ERR line too long")
			return
		}
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		cmd, arg := splitCmd(line)
		upperCmd := strings.ToUpper(cmd)
		if auth != nil && upperCmd != "QUIT" && !clientproto.AllowProtocolCommand("pop3", auth.UserID, rateLimit) {
			writeLine(rw, "-ERR command rate limit exceeded")
			return
		}
		switch upperCmd {
		case "CAPA":
			writeMultiline(rw, []string{
				"+OK Capability list follows",
				"USER",
				"UIDL",
				"TOP",
				".",
			})
		case "USER":
			if _, isTLS := conn.(*tls.Conn); !isTLS && getEnv("POP3_ALLOW_INSECURE_AUTH", "false") != "true" {
				writeLine(rw, "-ERR TLS required")
				return
			}
			if clientproto.IsAuthBlocked("pop3", remoteAddr, arg) {
				log.Warn().Str("ip", remoteAddr).Str("user", arg).Msg("POP3: auth blocked by throttle")
				writeLine(rw, "-ERR invalid login")
				return
			}
			username = arg
			writeLine(rw, "+OK")
		case "PASS":
			if username == "" {
				writeLine(rw, "-ERR USER required")
				continue
			}
			auth, err = clientproto.AuthenticateMailbox(context.Background(), s.db, username, arg)
			if err != nil {
				failedAuth++
				clientproto.RecordAuthFailure("pop3", remoteAddr, username)
				log.Warn().Str("ip", remoteAddr).Str("user", username).Msg("POP3: auth FAILED (bad password)")
				writeLine(rw, "-ERR invalid login")
				if failedAuth >= 5 {
					return
				}
				continue
			}
			clientproto.RecordAuthSuccess("pop3", remoteAddr, username)
			rateLimit = clientproto.LoadProtocolRateLimit(context.Background(), s.db, "pop3_rate_limit_per_minute", 150)
			messages, _ = clientproto.ListMessages(context.Background(), s.db, auth.MailboxID, "INBOX")
			deleted = map[int]bool{}
			writeLine(rw, "+OK maildrop ready")
		case "STAT":
			if auth == nil {
				writeLine(rw, "-ERR not authenticated")
				continue
			}
			count, size := mailboxStat(messages, deleted)
			writeLine(rw, fmt.Sprintf("+OK %d %d", count, size))
		case "LIST":
			if auth == nil {
				writeLine(rw, "-ERR not authenticated")
				continue
			}
			if arg == "" {
				lines := []string{fmt.Sprintf("+OK %d messages", len(messages))}
				for i, msg := range messages {
					if deleted[i] {
						continue
					}
					// Use the stored size instead of rebuilding the full raw
					// message per entry — rebuilding every message (with
					// attachment I/O) makes LIST O(n) heavy and times out on
					// large mailboxes. RETR still returns the exact bytes.
					lines = append(lines, fmt.Sprintf("%d %d", i+1, msg.SizeBytes))
				}
				lines = append(lines, ".")
				writeMultiline(rw, lines)
				continue
			}
			idx, err := strconv.Atoi(arg)
			if err != nil || idx < 1 || idx > len(messages) || deleted[idx-1] {
				writeLine(rw, "-ERR no such message")
				continue
			}
			writeLine(rw, fmt.Sprintf("+OK %d %d", idx, messages[idx-1].SizeBytes))
		case "UIDL":
			if auth == nil {
				writeLine(rw, "-ERR not authenticated")
				continue
			}
			if arg == "" {
				lines := []string{"+OK"}
				for i := range messages {
					if deleted[i] {
						continue
					}
					lines = append(lines, fmt.Sprintf("%d %d", i+1, clientproto.SyntheticUIDFromItem(&messages[i])))
				}
				lines = append(lines, ".")
				writeMultiline(rw, lines)
				continue
			}
			idx, err := strconv.Atoi(arg)
			if err != nil || idx < 1 || idx > len(messages) || deleted[idx-1] {
				writeLine(rw, "-ERR no such message")
				continue
			}
			writeLine(rw, fmt.Sprintf("+OK %d %d", idx, clientproto.SyntheticUIDFromItem(&messages[idx-1])))
		case "RETR":
			if auth == nil {
				writeLine(rw, "-ERR not authenticated")
				continue
			}
			idx, err := strconv.Atoi(arg)
			if err != nil || idx < 1 || idx > len(messages) || deleted[idx-1] {
				writeLine(rw, "-ERR no such message")
				continue
			}
			raw, err := clientproto.BuildRawMessageWithStore(context.Background(), s.db, &messages[idx-1], "./uploads")
			if err != nil {
				writeLine(rw, "-ERR cannot load message")
				continue
			}
			writeLine(rw, fmt.Sprintf("+OK %d octets", len(raw)))
			for _, row := range strings.Split(strings.ReplaceAll(string(raw), "\r\n", "\n"), "\n") {
				if strings.HasPrefix(row, ".") {
					row = "." + row
				}
				writeLine(rw, row)
			}
			writeLine(rw, ".")
		case "TOP":
			if auth == nil {
				writeLine(rw, "-ERR not authenticated")
				continue
			}
			parts := strings.Fields(arg)
			if len(parts) != 2 {
				writeLine(rw, "-ERR usage: TOP <msg> <lines>")
				continue
			}
			idx, err := strconv.Atoi(parts[0])
			linesCount, err2 := strconv.Atoi(parts[1])
			if err != nil || err2 != nil || idx < 1 || idx > len(messages) || deleted[idx-1] {
				writeLine(rw, "-ERR no such message")
				continue
			}
			raw, err := clientproto.BuildRawMessageWithStore(context.Background(), s.db, &messages[idx-1], "./uploads")
			if err != nil {
				writeLine(rw, "-ERR cannot load message")
				continue
			}
			writeLine(rw, "+OK")
			lines := strings.Split(strings.ReplaceAll(string(raw), "\r\n", "\n"), "\n")
			bodyStarted := false
			bodyLines := 0
			for _, row := range lines {
				if row == "" && !bodyStarted {
					bodyStarted = true
					writeLine(rw, "")
					continue
				}
				if bodyStarted {
					if bodyLines >= linesCount {
						break
					}
					bodyLines++
				}
				if strings.HasPrefix(row, ".") {
					row = "." + row
				}
				writeLine(rw, row)
			}
			writeLine(rw, ".")
		case "DELE":
			if auth == nil {
				writeLine(rw, "-ERR not authenticated")
				continue
			}
			idx, err := strconv.Atoi(arg)
			if err != nil || idx < 1 || idx > len(messages) || deleted[idx-1] {
				writeLine(rw, "-ERR no such message")
				continue
			}
			deleted[idx-1] = true
			writeLine(rw, "+OK marked")
		case "RSET":
			deleted = map[int]bool{}
			writeLine(rw, "+OK")
		case "NOOP":
			writeLine(rw, "+OK")
		case "QUIT":
			if auth != nil {
				var ids []string
				for i, msg := range messages {
					if deleted[i] {
						ids = append(ids, msg.ID)
					}
				}
				_ = clientproto.DeleteMessages(context.Background(), s.db, ids)
			}
			writeLine(rw, "+OK goodbye")
			return
		default:
			writeLine(rw, "-ERR unsupported")
		}
	}
}

func splitCmd(line string) (string, string) {
	parts := strings.SplitN(line, " ", 2)
	if len(parts) == 1 {
		return parts[0], ""
	}
	return parts[0], strings.TrimSpace(parts[1])
}

func writeLine(rw *bufio.ReadWriter, line string) {
	_, _ = rw.WriteString(line + "\r\n")
	_ = rw.Flush()
}

func writeMultiline(rw *bufio.ReadWriter, lines []string) {
	for _, line := range lines {
		writeLine(rw, line)
	}
}

func mailboxStat(messages []clientproto.MailMessage, deleted map[int]bool) (int, int) {
	count := 0
	size := 0
	for i, msg := range messages {
		if deleted[i] {
			continue
		}
		// Sum the stored sizes; do NOT rebuild each raw message here (that made
		// STAT O(n) with attachment I/O and timed out large mailboxes, which
		// broke POP3 bounce polling).
		count++
		size += int(msg.SizeBytes)
	}
	return count, size
}

func getEnv(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func getEnvInt(key string, def int) int {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return def
	}
	value, err := strconv.Atoi(raw)
	if err != nil || value <= 0 {
		return def
	}
	return value
}
