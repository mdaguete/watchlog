package mail

import (
	"errors"
	"fmt"
	netmail "net/mail"
	"net/url"
	"strconv"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/mailer"
)

// SyncPocketBase migrates WatchLog's SMTP URL and public URL settings into
// PocketBase's native app settings (SMTP + meta). It is idempotent and called
// on startup and whenever the admin settings are updated.
func SyncPocketBase(app core.App, smtpURL, watchlogURL string) error {
	if app == nil {
		return nil
	}
	settings := app.Settings()
	changed := false

	if strings.TrimSpace(watchlogURL) != "" {
		if u, err := url.Parse(strings.TrimSpace(watchlogURL)); err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != "" {
			settings.Meta.AppURL = strings.TrimRight(u.String(), "/")
			changed = true
		}
	}

	if strings.TrimSpace(smtpURL) != "" {
		cfg, err := ParseURL(strings.TrimSpace(smtpURL))
		if err != nil {
			return err
		}
		if !cfg.Configured() {
			return errors.New("SMTP URL is incomplete (host, port and sender are required)")
		}
		port, err := strconv.Atoi(cfg.Port)
		if err != nil || port <= 0 || port > 65535 {
			return fmt.Errorf("invalid SMTP port %q", cfg.Port)
		}
		settings.SMTP.Enabled = true
		settings.SMTP.Host = cfg.Host
		settings.SMTP.Port = port
		settings.SMTP.Username = cfg.User
		settings.SMTP.Password = cfg.Password
		settings.SMTP.TLS = cfg.TLS
		settings.SMTP.AuthMethod = mailer.SMTPAuthPlain
		if settings.Meta.AppName == "" || settings.Meta.AppName == "Acme" {
			settings.Meta.AppName = "WatchLog"
		}
		settings.Meta.SenderName = "WatchLog"
		settings.Meta.SenderAddress = cfg.From
		changed = true
	}

	if !changed {
		return nil
	}
	if settings.Meta.AppName == "" {
		settings.Meta.AppName = "WatchLog"
	}
	if settings.Meta.SenderName == "" {
		settings.Meta.SenderName = "WatchLog"
	}
	if settings.Meta.AppURL == "" {
		settings.Meta.AppURL = "http://localhost:8090"
	}
	if settings.Meta.SenderAddress == "" {
		settings.Meta.SenderAddress = "support@example.com"
	}
	if settings.Meta.AccentColor == "" {
		settings.Meta.AccentColor = "#1055c9"
	}
	return app.Save(settings)
}

// Configured reports whether PocketBase's native mailer has SMTP enabled.
func Configured(app core.App) bool {
	if app == nil || app.Settings() == nil {
		return false
	}
	s := app.Settings()
	return s.SMTP.Enabled && s.Meta.SenderAddress != ""
}

// SendViaPocketBase sends an HTML email using PocketBase's native mail client
// (app.NewMailClient) and the SMTP/meta settings stored in PocketBase.
func SendViaPocketBase(app core.App, to, subject, body string) error {
	if !Configured(app) {
		return errors.New("SMTP not configured in PocketBase")
	}
	s := app.Settings()
	fromName := s.Meta.SenderName
	if fromName == "" {
		fromName = "WatchLog"
	}
	fromAddr := s.Meta.SenderAddress
	if _, err := netmail.ParseAddress(fromAddr); err != nil {
		return fmt.Errorf("invalid PocketBase sender address %q: %w", fromAddr, err)
	}
	msg := &mailer.Message{
		From:    netmail.Address{Name: fromName, Address: fromAddr},
		To:      []netmail.Address{{Address: to}},
		Subject: subject,
		HTML:    wrapEmailHTML(subject, body),
	}
	return app.NewMailClient().Send(msg)
}
