# Email / SMTP

WatchLog sends email through **PocketBase's native mailer** (`app.NewMailClient().Send(...)`),
using PocketBase's SMTP and meta settings.

## Startup migration

On every startup (`pbapp.Bootstrap`) the legacy WatchLog settings are copied into PocketBase's
native app settings (idempotent):

- `settings.smtp_url` → PocketBase `SMTP` settings:
  - `smtp://user:pass@host:port/from@example.com` → `TLS=false` (STARTTLS), auth `PLAIN`
  - `smtps://user:pass@host:port/from@example.com` → `TLS=true` (implicit TLS, e.g. port 465)
  - `Enabled=true`, `Host`, `Port`, `Username`, `Password`
- `settings.watchlog_url` → PocketBase `Meta.AppURL`
- PocketBase `Meta.AppName` / `SenderName` = `WatchLog`, `Meta.SenderAddress` = SMTP URL sender

Implementation: `internal/mail/pocketbase.go` → `SyncPocketBase(app, smtpURL, watchlogURL)`.
Invalid/empty values are logged and skipped; the server keeps running.

The same sync runs when SMTP/public URL settings are changed from:
- `/admin` (`SaveAdmin`)
- setup wizard step 2 (`HandleSetup`)
- SPA admin (`APIAdminSave`)

## Sending

`internal/mail/pocketbase.go` → `SendViaPocketBase(app, to, subject, body)`:
- wraps the body with the existing WatchLog HTML email layout (`wrapEmailHTML`)
- creates a `mailer.Message` with From from PocketBase `Meta` settings
- sends via `app.NewMailClient().Send(...)`, which fires PocketBase's `OnMailerSend` hook

Handlers use `h.sendMail(...)` for:
- password reset links (`/forgot-password`)
- magic login links (`/magic-login`, `/auth/magic`)
- user invitations (admin + SPA API)

`internal/mail/mail.go` still provides `ParseURL`, `FormatURL` and `Config` used for parsing and
displaying the `smtp_url` setting; the legacy direct `mail.Send` is no longer used by handlers.

## PocketBase admin

SMTP settings are also visible/editable in the PocketBase dashboard at `/_/` on the separate admin port (default `:8091`, see [docs/admin.md](admin.md)) → Settings → Mail settings.

## Tests

- `internal/mail/pocketbase_test.go` — settings sync (smtps/STARTTLS), `SendViaPocketBase` using
  `*mailer.SMTPClient`, intercepted with `OnMailerSend`.
- `internal/pbapp/pbapp_test.go` — startup migration from `settings.smtp_url`/`watchlog_url` into
  PocketBase app settings on reopen.
