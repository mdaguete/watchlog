package auth

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// OIDCConfig holds the OpenID Connect provider settings stored in WatchLog's
// settings collection. Only a single OIDC provider ("oidc") is managed.
type OIDCConfig struct {
	Enabled      bool
	Issuer       string
	ClientID     string
	ClientSecret string
	DisplayName  string
}

// Configured reports whether the minimum OIDC settings are present.
func (c OIDCConfig) Configured() bool {
	return strings.TrimSpace(c.Issuer) != "" &&
		strings.TrimSpace(c.ClientID) != "" &&
		strings.TrimSpace(c.ClientSecret) != ""
}

// EffectiveDisplayName returns the provider label shown on the login screen.
func (c OIDCConfig) EffectiveDisplayName() string {
	if name := strings.TrimSpace(c.DisplayName); name != "" {
		return name
	}
	return "OIDC"
}

type oidcDiscoveryDocument struct {
	Issuer                string `json:"issuer"`
	AuthorizationEndpoint string `json:"authorization_endpoint"`
	TokenEndpoint         string `json:"token_endpoint"`
	UserinfoEndpoint      string `json:"userinfo_endpoint"`
	JWKSURI               string `json:"jwks_uri"`
}

// DiscoveredOIDC holds the endpoints resolved from an issuer's discovery
// document.
type DiscoveredOIDC struct {
	Issuer                string
	AuthorizationEndpoint string
	TokenEndpoint         string
	UserinfoEndpoint      string
	JWKSURI               string
}

const oidcDiscoveryPath = "/.well-known/openid-configuration"

// NormalizeOIDCIssuer returns the issuer base URL from either an issuer URL or
// a full discovery document URL (with or without the
// /.well-known/openid-configuration suffix and trailing slash).
func NormalizeOIDCIssuer(raw string) string {
	s := strings.TrimRight(strings.TrimSpace(raw), "/")
	s = strings.TrimSuffix(s, oidcDiscoveryPath)
	return strings.TrimRight(s, "/")
}

// DiscoverOIDC fetches <issuer>/.well-known/openid-configuration and returns
// the provider endpoints. The issuer argument may be either the issuer URL or
// the full discovery document URL. The issuer in the document must match the
// requested issuer (ignoring a trailing slash).
func DiscoverOIDC(ctx context.Context, issuer string) (*DiscoveredOIDC, error) {
	issuer = NormalizeOIDCIssuer(issuer)
	if issuer == "" {
		return nil, fmt.Errorf("issuer is required")
	}
	if !strings.HasPrefix(issuer, "http://") && !strings.HasPrefix(issuer, "https://") {
		return nil, fmt.Errorf("issuer must be an absolute http(s) URL")
	}

	reqCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, issuer+oidcDiscoveryPath, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("fetch discovery document: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("discovery endpoint returned status %d", resp.StatusCode)
	}

	var doc oidcDiscoveryDocument
	if err := json.NewDecoder(resp.Body).Decode(&doc); err != nil {
		return nil, fmt.Errorf("decode discovery document: %w", err)
	}
	if doc.Issuer != "" && strings.TrimRight(doc.Issuer, "/") != issuer {
		return nil, fmt.Errorf("discovery issuer mismatch: got %q, want %q", doc.Issuer, issuer)
	}
	if strings.TrimSpace(doc.AuthorizationEndpoint) == "" || strings.TrimSpace(doc.TokenEndpoint) == "" {
		return nil, fmt.Errorf("discovery document missing authorization/token endpoints")
	}

	return &DiscoveredOIDC{
		Issuer:                issuer,
		AuthorizationEndpoint: doc.AuthorizationEndpoint,
		TokenEndpoint:         doc.TokenEndpoint,
		UserinfoEndpoint:      doc.UserinfoEndpoint,
		JWKSURI:               doc.JWKSURI,
	}, nil
}

// SyncOIDC mirrors the OIDC settings into the PocketBase users auth
// collection so the SPA can use PocketBase's native OAuth2/OIDC flow.
func SyncOIDC(app core.App, cfg OIDCConfig) error {
	if app == nil {
		return nil
	}
	col, err := app.FindCollectionByNameOrId("users")
	if err != nil {
		return err
	}

	if !cfg.Enabled || !cfg.Configured() {
		col.OAuth2.Enabled = false
		col.OAuth2.Providers = nil
		col.OAuth2.MappedFields = core.OAuth2KnownFields{}
		return app.Save(col)
	}

	discovered, err := DiscoverOIDC(context.Background(), cfg.Issuer)
	if err != nil {
		return err
	}

	extra := map[string]any{
		"issuers": []string{discovered.Issuer},
	}
	if discovered.JWKSURI != "" {
		extra["jwksURL"] = discovered.JWKSURI
	}

	col.OAuth2.Enabled = true
	col.OAuth2.Providers = []core.OAuth2ProviderConfig{{
		Name:         "oidc",
		ClientId:     strings.TrimSpace(cfg.ClientID),
		ClientSecret: cfg.ClientSecret,
		AuthURL:      discovered.AuthorizationEndpoint,
		TokenURL:     discovered.TokenEndpoint,
		UserInfoURL:  discovered.UserinfoEndpoint,
		DisplayName:  cfg.EffectiveDisplayName(),
		Extra:        extra,
	}}
	col.OAuth2.MappedFields = core.OAuth2KnownFields{Username: "username"}
	return app.Save(col)
}
