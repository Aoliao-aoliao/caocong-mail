package mailhost

import (
	"errors"
	"regexp"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/pashagolub/pgxmock/v4"
)

func TestResolvePrefersAdminSetting(t *testing.T) {
	t.Setenv("MAIL_SERVER_HOSTNAME", "environment.example.com")
	t.Setenv("SMTP_DOMAIN", "smtp.example.com")
	mock, err := pgxmock.NewPool()
	if err != nil {
		t.Fatal(err)
	}
	defer mock.Close()
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT COALESCE(value #>> '{}', '')`)).
		WillReturnRows(pgxmock.NewRows([]string{"value"}).AddRow(" Mail.Configured.Example. "))

	got, err := Resolve(t.Context(), mock)
	if err != nil {
		t.Fatalf("Resolve() error = %v", err)
	}
	if got != "mail.configured.example" {
		t.Fatalf("Resolve() = %q, want configured setting", got)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestResolveFallsBackOnlyWhenSettingUnconfigured(t *testing.T) {
	for _, tc := range []struct {
		name       string
		settingErr error
		setting    string
		mailEnv    string
		smtpEnv    string
		want       string
	}{
		{name: "missing setting", settingErr: pgx.ErrNoRows, mailEnv: "mail.env.example", smtpEnv: "smtp.env.example", want: "mail.env.example"},
		{name: "empty setting", setting: " ", smtpEnv: "smtp.env.example", want: "smtp.env.example"},
		{name: "skip invalid first environment value", settingErr: pgx.ErrNoRows, mailEnv: "localhost", smtpEnv: "smtp.env.example", want: "smtp.env.example"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("MAIL_SERVER_HOSTNAME", tc.mailEnv)
			t.Setenv("SMTP_DOMAIN", tc.smtpEnv)
			mock, err := pgxmock.NewPool()
			if err != nil {
				t.Fatal(err)
			}
			defer mock.Close()
			expect := mock.ExpectQuery(regexp.QuoteMeta(`SELECT COALESCE(value #>> '{}', '')`))
			if tc.settingErr != nil {
				expect.WillReturnError(tc.settingErr)
			} else {
				expect.WillReturnRows(pgxmock.NewRows([]string{"value"}).AddRow(tc.setting))
			}
			got, err := Resolve(t.Context(), mock)
			if err != nil {
				t.Fatalf("Resolve() error = %v", err)
			}
			if got != tc.want {
				t.Fatalf("Resolve() = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestResolveDoesNotHideInvalidSettingOrDatabaseFailure(t *testing.T) {
	t.Setenv("MAIL_SERVER_HOSTNAME", "mail.env.example")
	for _, tc := range []struct {
		name       string
		settingErr error
		setting    string
	}{
		{name: "invalid configured value", setting: "localhost"},
		{name: "database failure", settingErr: errors.New("database unavailable")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			mock, err := pgxmock.NewPool()
			if err != nil {
				t.Fatal(err)
			}
			defer mock.Close()
			expect := mock.ExpectQuery(regexp.QuoteMeta(`SELECT COALESCE(value #>> '{}', '')`))
			if tc.settingErr != nil {
				expect.WillReturnError(tc.settingErr)
			} else {
				expect.WillReturnRows(pgxmock.NewRows([]string{"value"}).AddRow(tc.setting))
			}
			if got, err := Resolve(t.Context(), mock); err == nil {
				t.Fatalf("Resolve() = %q, want error", got)
			}
		})
	}
}

func TestIsFQDN(t *testing.T) {
	for _, tc := range []struct {
		value string
		want  bool
	}{
		{"mail.example.com", true},
		{"MAIL.EXAMPLE.COM.", true},
		{"localhost", false},
		{"mail.example.local", false},
		{"192.0.2.1", false},
		{"bad_name.example", false},
	} {
		if got := IsFQDN(tc.value); got != tc.want {
			t.Errorf("IsFQDN(%q) = %v, want %v", tc.value, got, tc.want)
		}
	}
}
