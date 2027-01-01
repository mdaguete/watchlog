package auth

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"ganigeorgiev.com/pocketbase/pocketbase"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

func oidcDiscoveryServer(t *testing.T) *httptest.Server {
	t.Helper()
	var srv *httptest.Server
	mux := http.NewServeMux()
	mux.HandleFunc("/.well-known/openid-configuration", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"issuer": "` + srv.URL + `",
			"authorization_endpoint": "` + srv.URL + `/authorize",
			"token_endpoint": "` + srv.URL + `/token",
			"userinfo_endpoint": "` + srv.URL + `/userinfo",
			"jwks_uri": "` + srv.URL + `/jwks"
		}`))
	})
	srv = httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

func TestNormalizeOIDCIssuer(t *testing.T) {
	cases := map[string]string{
		"https://id.example.com":                                       "https://id.example.com",
		"https://id.example.com/":                                      "https://id.example.com",
		"https://id.example.com/.well-known/openid-configuration":      "https://id.example.com",
		"https://id.example.com/.well-known/openid-configuration/":     "https://id.example.com",
		"  https://id.example.com/.well-known/openid-configuration  ":  "https://id.example.com",
		"https://id.example.com/oidc/.well-known/openid-configuration": "https://id.example.com/oidc",
		"https://id.example.com/oidc":                                  "https://id.example.com/oidc",
		"":                                                             "",
	}
	for in, want := range cases {
		if got := NormalizeOIDCIssuer(in); got != want {
			t.Errorf("NormalizeOIDCIssuer(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestDiscoverOIDC(t *testing.T) {
	srv := oidcDiscoveryServer(t)
	doc, err := DiscoverOIDC(context.Background(), srv.URL+"/")
	if err != nil {
		t.Fatalf("DiscoverOIDC: %v", err)
	}
	if doc.Issuer != srv.URL || doc.AuthorizationEndpoint != srv.URL+"/authorize" ||
		doc.TokenEndpoint != srv.URL+"/token" || doc.UserinfoEndpoint != srv.URL+"/userinfo" ||
		doc.JWKSURI != srv.URL+"/jwks" {
		t.Errorf("unexpected discovery: %+v", doc)
	}

	// Full discovery document URL is also accepted.
	doc, err = DiscoverOIDC(context.Background(), srv.URL+"/.well-known/openid-configuration")
	if err != nil {
		t.Fatalf("DiscoverOIDC with discovery URL: %v", err)
	}
	if doc.Issuer != srv.URL {
		t.Errorf("discovery URL issuer = %q, want %q", doc.Issuer, srv.URL)
	}

	if _, err := DiscoverOIDC(context.Background(), ""); err == nil {
		t.Error("expected error for empty issuer")
	}
	if _, err := DiscoverOIDC(context.Background(), "not-a-url"); err == nil {
		t.Error("expected error for invalid issuer")
	}
	bad := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.NotFound(w, r)
	}))
	defer bad.Close()
	if _, err := DiscoverOIDC(context.Background(), bad.URL); err == nil {
		t.Error("expected error for non-200 discovery")
	}
	mismatch := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"issuer":"https://other.example","authorization_endpoint":"https://x/a","token_endpoint":"https://x/t"}`))
	}))
	defer mismatch.Close()
	if _, err := DiscoverOIDC(context.Background(), mismatch.URL); err == nil {
		t.Error("expected error for issuer mismatch")
	}
}

func TestSyncOIDC(t *testing.T) {
	srv := oidcDiscoveryServer(t)
	app := pocketbase.NewWithConfig(pocketbase.Config{DefaultDataDir: t.TempDir(), HideStartBanner: true})
	if err := app.Bootstrap(); err != nil {
		t.Fatal(err)
	}
	defer app.ClearBootstrap()

	// WatchLog's users collection defines a username field (PocketBase's
	// default auth collection does not), which the provider maps on creation.
	usersCol, _ := app.FindCollectionByNameOrId("users")
	usersCol.Fields.Add(&core.TextField{Name: "username"})
	if err := app.Save(usersCol); err != nil {
		t.Fatalf("add username field: %v", err)
	}

	if err := SyncOIDC(nil, OIDCConfig{Enabled: true}); err != nil {
		t.Errorf("nil app should be no-op: %v", err)
	}

	// Incomplete config disables the provider without error.
	if err := SyncOIDC(app, OIDCConfig{Enabled: true, Issuer: srv.URL}); err != nil {
		t.Fatalf("SyncOIDC incomplete: %v", err)
	}
	col, _ := app.FindCollectionByNameOrId("users")
	if col.OAuth2.Enabled || len(col.OAuth2.Providers) != 0 {
		t.Error("incomplete OIDC config should disable provider")
	}

	cfg := OIDCConfig{
		Enabled:      true,
		Issuer:       srv.URL + "/",
		ClientID:     "watchlog-client",
		ClientSecret: "super-secret",
		DisplayName:  "PocketID",
	}
	if err := SyncOIDC(app, cfg); err != nil {
		t.Fatalf("SyncOIDC enabled: %v", err)
	}
	col, _ = app.FindCollectionByNameOrId("users")
	if !col.OAuth2.Enabled || len(col.OAuth2.Providers) != 1 {
		t.Fatalf("OIDC provider not enabled: %+v", col.OAuth2)
	}
	p := col.OAuth2.Providers[0]
	if p.Name != "oidc" || p.ClientId != "watchlog-client" || p.ClientSecret != "super-secret" ||
		p.DisplayName != "PocketID" || p.AuthURL != srv.URL+"/authorize" ||
		p.TokenURL != srv.URL+"/token" || p.UserInfoURL != srv.URL+"/userinfo" {
		t.Errorf("unexpected provider config: %+v", p)
	}
	if got := p.Extra["jwksURL"]; got != srv.URL+"/jwks" {
		t.Errorf("jwksURL = %v", got)
	}
	switch issuers := p.Extra["issuers"].(type) {
	case []string:
		if len(issuers) != 1 || issuers[0] != srv.URL {
			t.Errorf("issuers = %#v", issuers)
		}
	case []any:
		if len(issuers) != 1 || issuers[0] != srv.URL {
			t.Errorf("issuers = %#v", issuers)
		}
	default:
		t.Errorf("issuers = %#v", p.Extra["issuers"])
	}
	if col.OAuth2.MappedFields.Username != "username" {
		t.Errorf("mapped username = %q", col.OAuth2.MappedFields.Username)
	}

	// Disabling clears the provider.
	if err := SyncOIDC(app, OIDCConfig{Enabled: false}); err != nil {
		t.Fatalf("SyncOIDC disable: %v", err)
	}
	col, _ = app.FindCollectionByNameOrId("users")
	if col.OAuth2.Enabled || len(col.OAuth2.Providers) != 0 {
		t.Error("OIDC should be disabled")
	}

	// Discovery failure returns an error.
	if err := SyncOIDC(app, OIDCConfig{Enabled: true, Issuer: "http://127.0.0.1:1", ClientID: "c", ClientSecret: "s"}); err == nil {
		t.Error("expected discovery error")
	}

	// Missing collection returns an error.
	col, _ = app.FindCollectionByNameOrId("users")
	if err := app.Delete(col); err != nil {
		t.Fatal(err)
	}
	if err := SyncOIDC(app, OIDCConfig{Enabled: false}); err == nil {
		t.Error("expected error when users collection is missing")
	}
}
