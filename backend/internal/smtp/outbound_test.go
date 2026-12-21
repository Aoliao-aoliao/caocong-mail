package smtp

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"net"
	"net/textproto"
	"strings"
	"testing"
	"time"
)

func TestSendChannelDomainMatchingAndPriority(t *testing.T) {
	if !sendChannelDomainMatches("", "mail.example.com") {
		t.Fatal("empty-domain channel must be a global fallback")
	}
	if !sendChannelDomainMatches(" EXAMPLE.COM. ", "example.com") {
		t.Fatal("domain matching must be case-insensitive and tolerate a trailing dot")
	}
	if sendChannelDomainMatches("other.example", "example.com") {
		t.Fatal("channel for a different sender domain matched")
	}

	now := time.Now()
	channels := []sendChannelCandidate{
		{ID: "global-low", Priority: 1, CreatedAt: now.Add(-time.Hour)},
		{ID: "exact-low", FromDomain: "example.com", Priority: -100, CreatedAt: now},
		{ID: "global-high-new", Priority: 50, CreatedAt: now},
		{ID: "global-high-old", Priority: 50, CreatedAt: now.Add(-time.Minute)},
	}
	sortSendChannelCandidates(channels, "example.com")
	want := []string{"exact-low", "global-high-old", "global-high-new", "global-low"}
	for i := range want {
		if channels[i].ID != want[i] {
			t.Fatalf("candidate order = %#v, want %v", channels, want)
		}
	}
}

func TestMXHostListDropsNullMX(t *testing.T) {
	got := mxHostList([]*net.MX{
		{Host: "mx.example.com.", Pref: 5},
		{Host: ".", Pref: 0},
		{Host: " backup.example.net. ", Pref: 10},
	})
	want := []string{"mx.example.com", "backup.example.net"}
	if len(got) != len(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("got %v, want %v", got, want)
		}
	}
}

func TestIsEHLOName(t *testing.T) {
	cases := []struct {
		name string
		want bool
	}{
		{"mail.example.com", true},
		{"example.com", true},
		{"a.b.c.example.co.uk", true},
		{"mail-1.example.com", true},
		{"MAIL.EXAMPLE.COM", true},
		{"localhost", false},               // the net/smtp default that peers reject
		{"localhost.localdomain", false},   // qualified but still loopback
		{"mail.example.local", false},      // mDNS, never routable
		{"backend", false},                 // unqualified service name
		{"3f9a1c7b2e04", false},            // container ID
		{"192.0.2.10", false},              // bare IPv4, needs brackets to be legal
		{"2001:db8::1", false},             // bare IPv6
		{"", false},                        // nothing configured
		{"-bad.example.com", false},        // label may not start with a hyphen
		{"bad-.example.com", false},        // ...or end with one
		{"under_score.example.com", false}, // not a legal hostname character
		{"mail..example.com", false},       // empty label
	}
	for _, tc := range cases {
		if got := isEHLOName(tc.name); got != tc.want {
			t.Errorf("isEHLOName(%q) = %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestOutboundHelloName(t *testing.T) {
	cases := []struct {
		name       string
		mailHost   string
		smtpDomain string
		want       string
		wantErr    bool
	}{
		{"fqdn mail host", "mail.example.com", "localhost", "mail.example.com", false},
		{"trailing dot trimmed", "mail.example.com.", "", "mail.example.com", false},
		{"falls back to smtp domain", "", "example.com", "example.com", false},
		{"skips unusable mail host", "localhost", "example.com", "example.com", false},
		{"localhost is rejected", "localhost", "localhost", "localhost", true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("MAIL_SERVER_HOSTNAME", tc.mailHost)
			t.Setenv("SMTP_DOMAIN", tc.smtpDomain)
			got, err := outboundHelloName()
			if (err != nil) != tc.wantErr {
				t.Fatalf("error = %v, wantErr %v", err, tc.wantErr)
			}
			if got != tc.want {
				t.Fatalf("name = %q, want %q", got, tc.want)
			}
		})
	}
}

// A permanent rejection must stay recognisable after deliverDirectMX flattens
// every MX host's error into one string, otherwise the submission path files it
// as transient and suppresses a recipient that was never at fault.
func TestIsPermanentRejectionSurvivesFlattening(t *testing.T) {
	flattened := &permanentError{errors.New("deliver to example.com: mx.example.com: 550 Access denied - Invalid HELO name")}
	if !isPermanentRejection(flattened) {
		t.Error("flattened permanent error not recognised")
	}
	if !isPermanentRejection(&textproto.Error{Code: 550, Msg: "denied"}) {
		t.Error("bare 5xx not recognised")
	}
	if isPermanentRejection(errors.New("deliver to example.com: mx.example.com: i/o timeout")) {
		t.Error("transient error reported as permanent")
	}
}

// Only a verdict on the address itself may suppress it. The timeout cases are the
// regression that mattered in production: they had been suppressing valid
// mailboxes at major providers for a week at a time.
func TestIsRecipientRejection(t *testing.T) {
	cases := []struct {
		name string
		err  error
		want bool
	}{
		{
			"gmail no such account",
			&recipientError{errors.New(`deliver to gmail.com: 550 "5.2.1 The email account that you tried to reach does not exist"`)},
			true,
		},
		{
			"mailbox not found",
			&permanentError{errors.New(`deliver to nqmo.com: 550 "5.1.1 Mailbox not found"`)},
			true,
		},
		{
			"local policy guard",
			&recipientError{errors.New("blocked: disposable email domain mailto.plus")},
			true,
		},
		{
			"rejected for our helo name",
			&permanentError{errors.New("deliver to example.org: mx.example.org: 550 Access denied - Invalid HELO name (See RFC2821 4.1.1.1)")},
			false,
		},
		{
			"rejected for our envelope sender",
			&permanentError{errors.New("deliver to example.org: mx.example.org: 550 Sender verify failed")},
			false,
		},
		{
			"read timeout mid-session",
			errors.New("deliver to example.org: mx.example.org: read tcp 192.168.128.6:56418->198.51.100.7:25: i/o timeout"),
			false,
		},
		{
			"connection refused",
			errors.New("deliver to example.com: mx.example.com: dial tcp 203.0.113.9:25: connect: connection refused"),
			false,
		},
		{
			"transient 4xx deferral",
			&textproto.Error{Code: 451, Msg: "4.7.1 greylisted, try again later"},
			false,
		},
	}
	for _, tc := range cases {
		if got := isRecipientRejection(tc.err); got != tc.want {
			t.Errorf("%s: isRecipientRejection = %v, want %v", tc.name, got, tc.want)
		}
	}
}

// The peer is allowed to stall at any one step; only a stall longer than the idle
// window is a failure. This is the slow-receiver case: a ~20s greet-pause plus a
// ~20s pause before the RCPT answer used to exceed a single 30s session deadline.
func TestIdleTimeoutConnMeasuresPerOperation(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	defer listener.Close()

	const pause = 150 * time.Millisecond
	go func() {
		peer, err := listener.Accept()
		if err != nil {
			return
		}
		defer peer.Close()
		// Three consecutive pauses, each inside the idle window but together well
		// past it, mimicking a server that delays every step.
		for i := 0; i < 3; i++ {
			time.Sleep(pause)
			if _, err := peer.Write([]byte("220 ok\r\n")); err != nil {
				return
			}
		}
	}()

	raw, err := net.Dial("tcp", listener.Addr().String())
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer raw.Close()
	conn := &idleTimeoutConn{Conn: raw, idle: 2 * pause}

	buf := make([]byte, 8)
	for i := 0; i < 3; i++ {
		if _, err := io.ReadFull(conn, buf); err != nil {
			t.Fatalf("read %d after %v of cumulative pauses: %v", i+1, time.Duration(i+1)*pause, err)
		}
	}
}

func TestIsPermanentSMTPError(t *testing.T) {
	cases := []struct {
		name string
		err  error
		want bool
	}{
		{"5xx rejection", &textproto.Error{Code: 550, Msg: "mailbox unavailable"}, true},
		{"wrapped 5xx", fmt.Errorf("rcpt: %w", &textproto.Error{Code: 553, Msg: "bad address"}), true},
		{"4xx deferral", &textproto.Error{Code: 451, Msg: "try again later"}, false},
		{"dns failure", errors.New("dial tcp: lookup mx.example.com: no such host"), false},
	}
	for _, tc := range cases {
		if got := isPermanentSMTPError(tc.err); got != tc.want {
			t.Errorf("%s: got %v, want %v", tc.name, got, tc.want)
		}
	}
}

// Once DATA receives its final 250, the relay owns the message. A connection
// loss during QUIT must not make the caller refund quota and send a duplicate.
func TestSendSMTPTreatsAcceptedDataAsSuccessWhenQuitDisconnects(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	defer listener.Close()

	serverErr := make(chan error, 1)
	go func() {
		conn, err := listener.Accept()
		if err != nil {
			serverErr <- err
			return
		}
		defer conn.Close()
		rw := bufio.NewReadWriter(bufio.NewReader(conn), bufio.NewWriter(conn))
		write := func(line string) error {
			if _, err := rw.WriteString(line + "\r\n"); err != nil {
				return err
			}
			return rw.Flush()
		}
		readPrefix := func(prefix string) error {
			line, err := rw.ReadString('\n')
			if err != nil {
				return err
			}
			if !strings.HasPrefix(strings.ToUpper(line), prefix) {
				return fmt.Errorf("command %q does not start with %q", line, prefix)
			}
			return nil
		}

		if err := write("220 test relay"); err != nil {
			serverErr <- err
			return
		}
		if err := readPrefix("EHLO"); err != nil {
			serverErr <- err
			return
		}
		if err := write("250 test relay"); err != nil {
			serverErr <- err
			return
		}
		for _, command := range []string{"MAIL FROM:", "RCPT TO:"} {
			if err := readPrefix(command); err != nil {
				serverErr <- err
				return
			}
			if err := write("250 ok"); err != nil {
				serverErr <- err
				return
			}
		}
		if err := readPrefix("DATA"); err != nil {
			serverErr <- err
			return
		}
		if err := write("354 continue"); err != nil {
			serverErr <- err
			return
		}
		for {
			line, err := rw.ReadString('\n')
			if err != nil {
				serverErr <- err
				return
			}
			if line == ".\r\n" {
				break
			}
		}
		if err := write("250 queued"); err != nil {
			serverErr <- err
			return
		}
		if err := readPrefix("QUIT"); err != nil {
			serverErr <- err
			return
		}
		// Deliberately close without the QUIT response.
		serverErr <- nil
	}()

	err = sendSMTP(listener.Addr().String(), "127.0.0.1", "mail.example.com", false, nil,
		"sender@example.com", []string{"recipient@example.net"}, []byte("Subject: test\r\n\r\nbody"), false)
	if err != nil {
		t.Fatalf("sendSMTP after DATA acceptance: %v", err)
	}
	if err := <-serverErr; err != nil {
		t.Fatalf("fake SMTP server: %v", err)
	}
}
