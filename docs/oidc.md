# OIDC / OpenID Connect login

WatchLog supports single sign-on through a generic OpenID Connect provider using
PocketBase's native OAuth2/OIDC implementation. The recommended provider is
[Pocket ID](https://pocket-id.org/) (e.g. `https://id.example.com`), but any
OIDC-compliant provider with discovery support works.

## Configuring Pocket ID

1. In Pocket ID, create a new OIDC client for WatchLog.
2. Set the callback/redirect URL to:
   `https://<watchlog-host>/api/oauth2-redirect`
   (the admin page also shows this URL).
3. Copy the generated **Client ID** and **Client Secret**.

## Configuring WatchLog

Sign in as the admin user and open `#/admin` → **Authentication** → **OIDC
(OpenID Connect)**:

- **Allow OIDC login**: enable.
- **Display name**: e.g. `PocketID` (used on the login button).
- **Issuer URL**: `https://id.example.com` or the full discovery URL
  `https://id.example.com/.well-known/openid-configuration` (WatchLog accepts
  both, normalizes to the issuer base and fetches the discovery document on
  save/startup).
- **Client ID** / **Client Secret**: from Pocket ID.

Save. WatchLog validates the issuer discovery document and mirrors the provider
into the PocketBase `users` auth collection (`OAuth2` config). The client secret
is stored in the `settings` collection and is never returned by the admin API
(only a masked hint).

## Behaviour

- **Login**: the login screen shows a `Sign in with <Display name>` button.
  It uses PocketBase's OAuth2 flow with PKCE (default) via the vendored JS SDK
  (popup + realtime callback to `/api/oauth2-redirect`).
- **New users**: anyone who authenticates at the IdP gets a WatchLog account
  automatically. This is allowed even when `Allow registration` is disabled, so
  OIDC can be the only sign-up method. Regular password registration still
  respects `Allow registration`.
- **Existing users**: PocketBase links an existing `users` record by verified
  email (`email_verified=true` claim from the IdP), so existing accounts keep
  their library. If the IdP does not mark the email as verified, the account
  will not be linked automatically.
- **Usernames**: the collection requires a username. `preferred_username` is
  used when available; otherwise WatchLog derives a unique fallback from the
  email local part, name or `sub` (`oidc_<sub>`).
- **Blocked users**: blocked accounts are rejected before authentication.
- **Disabling**: unchecking OIDC removes the provider from the PocketBase
  collection; existing users and password/magic-link login stay untouched.
- **Multiple providers**: only one OIDC provider (`oidc`) is managed. PocketBase
  also has `oidc2`/`oidc3` slots but WatchLog does not configure them.

## Settings keys

| Key | Value |
|-----|-------|
| `auth_oidc` | `enabled` / `disabled` (default disabled) |
| `oidc_issuer` | Issuer URL (without trailing slash) |
| `oidc_client_id` | OIDC client ID |
| `oidc_client_secret` | OIDC client secret |
| `oidc_display_name` | Label shown on the login button (default `OIDC`) |

## Implementation notes

- `internal/auth/oidc.go` — `OIDCConfig`, `DiscoverOIDC`, `SyncOIDC`.
- `internal/auth/pbconfig.go` — `SyncPocketBase` keeps the users `createRule`
  public when OIDC is enabled (PocketBase creates OIDC users through its internal
  record create endpoint) while hooks gate non-OIDC registration.
- `internal/pbapp/hooks.go` — `OnRecordAuthWithOAuth2Request` rejects disabled
  OIDC, non-`oidc` providers and blocked users, and fills the username fallback.
- `internal/handlers/spa_api.go` — `/api/status` exposes `auth_oidc` and
  `oidc_display_name`; `/api/admin` reads/saves OIDC settings with discovery
  validation and never returns the client secret.
- `web/spa/app.js` — OIDC login button (`pb.collection('users').authWithOAuth2`)
  and admin OIDC form.

## Requirements / caveats

- PocketBase's OIDC provider configuration requires a non-empty `clientSecret`
  (confidential client). Pocket ID clients are confidential.
- The redirect URI must match exactly the one registered in the IdP.
- HTTPS is required in production for the OAuth2 redirect flow and secure
  cookies.
- Discovery is performed at startup and when saving the admin settings; if the
  IdP is temporarily unreachable at startup the previously saved provider config
  remains active and a warning is logged.
