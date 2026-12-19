package main

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"ganigeorgiev.com/pocketbase/pocketbase"
)

func TestParseConfig(t *testing.T) {
	noEnv := func(string) string { return "" }
	cfg, err := parseConfig(nil, noEnv)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.addr != ":8080" || cfg.adminAddr != ":8091" || cfg.dataDir != "." {
		t.Errorf("defaults = %+v", cfg)
	}

	env := func(key string) string {
		if key == "ADMIN_ADDR" {
			return "127.0.0.1:9999"
		}
		return ""
	}
	cfg, err = parseConfig(nil, env)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.adminAddr != "127.0.0.1:9999" {
		t.Errorf("ADMIN_ADDR default = %q", cfg.adminAddr)
	}

	cfg, err = parseConfig([]string{"-addr", ":18080", "-admin-addr", "", "-datadir", "/data"}, noEnv)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.addr != ":18080" || cfg.adminAddr != "" || cfg.dataDir != "/data" {
		t.Errorf("flags = %+v", cfg)
	}

	if _, err := parseConfig([]string{"-addr", ":9000", "-admin-addr", ":9000"}, noEnv); err == nil {
		t.Error("expected error when admin-addr equals addr")
	}
	if _, err := parseConfig([]string{"-unknown"}, noEnv); err == nil {
		t.Error("expected error for unknown flag")
	}
}

func TestLegacyHashRedirect(t *testing.T) {
	for _, tc := range []struct {
		path     string
		hashPath string
		want     string
	}{
		{"/magic-login?token=abc", "/magic-login", "/#/magic-login?token=abc"},
		{"/auth/magic?token=xyz", "/magic-login", "/#/magic-login?token=xyz"},
		{"/reset-password?token=r", "/reset-password", "/#/reset-password?token=r"},
		{"/invite?token=i", "/invite", "/#/invite?token=i"},
		{"/magic-login", "/magic-login", "/#/magic-login"},
	} {
		req := httptest.NewRequest("GET", tc.path, nil)
		w := httptest.NewRecorder()
		legacyHashRedirect(tc.hashPath)(w, req)
		if w.Code != http.StatusFound {
			t.Errorf("%s status = %d, want 302", tc.path, w.Code)
		}
		if got := w.Header().Get("Location"); got != tc.want {
			t.Errorf("%s location = %q, want %q", tc.path, got, tc.want)
		}
	}
}

func TestNewAdminMux(t *testing.T) {
	app := pocketbase.NewWithConfig(pocketbase.Config{DefaultDataDir: t.TempDir(), HideStartBanner: true})
	if err := app.Bootstrap(); err != nil {
		t.Fatal(err)
	}
	defer app.ClearBootstrap()

	mux, err := newAdminMux(app)
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(mux)
	defer srv.Close()

	client := &http.Client{
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	get := func(path string) (int, string, string) {
		t.Helper()
		resp, err := client.Get(srv.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		body, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, resp.Header.Get("Location"), string(body)
	}

	if code, _, body := get("/_/"); code != http.StatusOK || body == "" {
		t.Errorf("GET /_/ = %d, body %q", code, body)
	}
	if code, loc, _ := get("/_"); code != http.StatusFound || loc != "/_/" {
		t.Errorf("GET /_ = %d location %q", code, loc)
	}
	if code, _, _ := get("/api/settings"); code != http.StatusUnauthorized {
		t.Errorf("GET /api/settings = %d, want 401", code)
	}
	if code, _, _ := get("/api/health"); code != http.StatusOK {
		t.Errorf("GET /api/health = %d, want 200", code)
	}
}
