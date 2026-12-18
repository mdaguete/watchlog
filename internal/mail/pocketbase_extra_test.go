package mail_test

import (
	"strings"
	"testing"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"github.com/mdaguete/watchlog/internal/mail"
)

func TestSyncPocketBaseEdgeCases(t *testing.T) {
	if err := mail.SyncPocketBase(nil, "", ""); err != nil {
		t.Errorf("SyncPocketBase(nil) = %v", err)
	}
	if mail.Configured(nil) {
		t.Error("Configured(nil) should be false")
	}
	if err := mail.SendViaPocketBase(nil, "to@example.com", "s", "b"); err == nil {
		t.Error("SendViaPocketBase(nil) should error")
	}

	app := newTestApp(t)
	// Invalid watchlog URL is ignored; invalid smtp URLs return errors.
	if err := mail.SyncPocketBase(app, "", "not a url"); err != nil {
		t.Errorf("invalid watchlog URL should be ignored: %v", err)
	}
	if err := mail.SyncPocketBase(app, "http://host/from", ""); err == nil {
		t.Error("unsupported smtp scheme should error")
	}
	if err := mail.SyncPocketBase(app, "smtp://host/", ""); err == nil {
		t.Error("incomplete smtp URL should error")
	}
	if err := mail.SyncPocketBase(app, "smtp://host:notaport/from@x.com", ""); err == nil {
		t.Error("invalid port should error")
	}
	if err := mail.SyncPocketBase(app, "smtp://host:70000/from@x.com", ""); err == nil {
		t.Error("out-of-range port should error")
	}

	// Only a watchlog URL: fills default meta values.
	s := app.Settings()
	s.Meta.AppName = ""
	s.Meta.SenderName = ""
	s.Meta.SenderAddress = ""
	s.Meta.AccentColor = ""
	s.Meta.AppURL = ""
	if err := mail.SyncPocketBase(app, "", "https://watch.example.com/"); err != nil {
		t.Fatalf("SyncPocketBase URL only: %v", err)
	}
	s = app.Settings()
	if s.Meta.AppName != "WatchLog" || s.Meta.SenderName != "WatchLog" ||
		s.Meta.AppURL != "https://watch.example.com" || s.Meta.SenderAddress != "support@example.com" ||
		s.Meta.AccentColor != "#1055c9" {
		t.Errorf("defaults not filled: %+v", s.Meta)
	}
}

func TestSendViaPocketBaseValidation(t *testing.T) {
	app := newTestApp(t)
	if mail.Configured(app) {
		t.Error("fresh app should not be configured")
	}
	if err := mail.SendViaPocketBase(app, "u@example.com", "s", "b"); err == nil {
		t.Error("unconfigured SendViaPocketBase should error")
	}
	if err := mail.SyncPocketBase(app, "smtp://user:pass@localhost:2525/watchlog@example.com", ""); err != nil {
		t.Fatal(err)
	}
	s := app.Settings()
	s.Meta.SenderName = ""
	s.Meta.SenderAddress = "not-an-address"
	if err := mail.SendViaPocketBase(app, "u@example.com", "s", "b"); err == nil || !strings.Contains(err.Error(), "invalid PocketBase sender") {
		t.Errorf("invalid sender err = %v", err)
	}

	// Empty SenderName falls back to WatchLog.
	s = app.Settings()
	s.Meta.SenderName = ""
	s.Meta.SenderAddress = "watchlog@example.com"
	var capturedName string
	app.OnMailerSend().BindFunc(func(e *core.MailerEvent) error {
		capturedName = e.Message.From.Name
		return nil
	})
	if err := mail.SendViaPocketBase(app, "u@example.com", "s", "b"); err != nil {
		t.Fatalf("SendViaPocketBase: %v", err)
	}
	if capturedName != "WatchLog" {
		t.Errorf("From.Name = %q, want WatchLog", capturedName)
	}
}
