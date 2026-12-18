package mail_test

import (
	"strings"
	"testing"

	"ganigeorgiev.com/pocketbase/pocketbase"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/mailer"

	"github.com/mdaguete/watchlog/internal/mail"
)

func newTestApp(t *testing.T) *pocketbase.PocketBase {
	t.Helper()
	app := pocketbase.NewWithConfig(pocketbase.Config{
		DefaultDataDir:  t.TempDir(),
		HideStartBanner: true,
	})
	if err := app.Bootstrap(); err != nil {
		t.Fatalf("bootstrap: %v", err)
	}
	t.Cleanup(func() { _ = app.ClearBootstrap() })
	return app
}

func TestSyncPocketBase(t *testing.T) {
	app := newTestApp(t)

	err := mail.SyncPocketBase(app,
		"smtps://user:pass123@smtp.example.com:465/noreply@example.com",
		"https://watch.example.com/")
	if err != nil {
		t.Fatalf("SyncPocketBase: %v", err)
	}
	s := app.Settings()
	if !s.SMTP.Enabled || s.SMTP.Host != "smtp.example.com" || s.SMTP.Port != 465 ||
		s.SMTP.Username != "user" || s.SMTP.Password != "pass123" || !s.SMTP.TLS {
		t.Errorf("unexpected SMTP settings: %+v", s.SMTP)
	}
	if s.Meta.SenderAddress != "noreply@example.com" || s.Meta.SenderName != "WatchLog" {
		t.Errorf("unexpected sender meta: %+v", s.Meta)
	}
	if s.Meta.AppURL != "https://watch.example.com" {
		t.Errorf("AppURL = %q", s.Meta.AppURL)
	}
	if !mail.Configured(app) {
		t.Error("Configured should be true after sync")
	}

	// STARTTLS SMTP URL.
	if err := mail.SyncPocketBase(app, "smtp://relay.local:587/app@local.test", ""); err != nil {
		t.Fatalf("SyncPocketBase smtp: %v", err)
	}
	s = app.Settings()
	if s.SMTP.TLS || s.SMTP.Port != 587 || s.SMTP.Host != "relay.local" {
		t.Errorf("unexpected STARTTLS settings: %+v", s.SMTP)
	}
}

func TestSendViaPocketBaseUsesNativeMailer(t *testing.T) {
	app := newTestApp(t)
	if err := mail.SyncPocketBase(app, "smtp://user:pass@localhost:2525/watchlog@example.com", "http://localhost:8080"); err != nil {
		t.Fatal(err)
	}
	var captured *mailer.Message
	var usedMailer mailer.Mailer
	app.OnMailerSend().BindFunc(func(e *core.MailerEvent) error {
		captured = e.Message
		usedMailer = e.Mailer
		return nil // intercept: don't actually connect to SMTP
	})

	err := mail.SendViaPocketBase(app, "user@example.com", "Hello", "<p>Body</p>")
	if err != nil {
		t.Fatalf("SendViaPocketBase: %v", err)
	}
	if captured == nil {
		t.Fatal("PocketBase OnMailerSend hook was not triggered")
	}
	if _, ok := usedMailer.(*mailer.SMTPClient); !ok {
		t.Errorf("mailer type = %T, want *mailer.SMTPClient", usedMailer)
	}
	if captured.Subject != "Hello" || len(captured.To) != 1 || captured.To[0].Address != "user@example.com" {
		t.Errorf("unexpected message: %+v", captured)
	}
	if captured.From.Address != "watchlog@example.com" || captured.From.Name != "WatchLog" {
		t.Errorf("unexpected From: %+v", captured.From)
	}
	if !strings.Contains(captured.HTML, "WatchLog") || !strings.Contains(captured.HTML, "<p>Body</p>") {
		t.Error("HTML body not wrapped/rendered")
	}
}
