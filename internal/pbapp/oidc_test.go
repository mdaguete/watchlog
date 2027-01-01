package pbapp

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"ganigeorgiev.com/pocketbase/pocketbase/apis"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	pbauth "ganigeorgiev.com/pocketbase/pocketbase/tools/auth"

	"github.com/mdaguete/watchlog/internal/auth"
)

func TestOIDCUsernameFallback(t *testing.T) {
	app, _ := openTestApp(t)
	createUserRecord(t, app, "alice", "secret123")

	if got := oidcUsername(app, &pbauth.AuthUser{Username: "alice", Email: "alice@example.com"}); got != "alice2" {
		t.Errorf("colliding preferred username = %q, want alice2", got)
	}
	if got := oidcUsername(app, &pbauth.AuthUser{Email: "bob@example.com"}); got != "bob" {
		t.Errorf("email fallback = %q, want bob", got)
	}
	if got := oidcUsername(app, &pbauth.AuthUser{Id: "sub-123"}); got != "oidc_sub-123" {
		t.Errorf("id fallback = %q, want oidc_sub-123", got)
	}
	if got := oidcUsername(app, &pbauth.AuthUser{}); got != "oidc_user" {
		t.Errorf("empty fallback = %q, want oidc_user", got)
	}
	if got := oidcUsername(app, nil); got != "oidc_user" {
		t.Errorf("nil user fallback = %q, want oidc_user", got)
	}
}

func TestOIDCOnlyRegistrationAndAuthHook(t *testing.T) {
	app, _ := openTestApp(t)

	settingsCol, _ := app.FindCollectionByNameOrId("settings")
	set := func(key, value string) {
		rec, err := app.FindFirstRecordByFilter("settings", "key = {:k}", map[string]any{"k": key})
		if err != nil || rec == nil {
			rec = core.NewRecord(settingsCol)
			rec.Set("key", key)
		}
		rec.Set("value", value)
		if err := app.SaveNoValidate(rec); err != nil {
			t.Fatal(err)
		}
	}
	set("auth_registration", "disabled")
	set("auth_oidc", "enabled")
	if err := auth.SyncPocketBase(app, false, false, true); err != nil {
		t.Fatal(err)
	}

	// Create rule stays public so PocketBase's internal OAuth2 create request
	// can pass the rule check, while the hook blocks regular registration.
	col, _ := app.FindCollectionByNameOrId("users")
	if col.CreateRule == nil || *col.CreateRule != "" {
		t.Fatal("OIDC should keep the users create rule public")
	}

	router, err := apis.NewRouter(app)
	if err != nil {
		t.Fatal(err)
	}
	mux, err := router.BuildMux()
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(mux)
	defer srv.Close()

	body, _ := json.Marshal(map[string]any{
		"username": "dave", "email": "dave@example.com",
		"password": "secret123", "passwordConfirm": "secret123",
	})
	res, err := http.Post(srv.URL+"/api/collections/users/records", "application/json", bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode == 200 {
		t.Error("regular registration succeeded while auth_registration=disabled")
	}

	// OAuth2 hook provisions a fallback username for new OIDC users.
	ev := &core.RecordAuthWithOAuth2RequestEvent{
		RequestEvent: &core.RequestEvent{App: app},
		ProviderName: "oidc",
		OAuth2User:   &pbauth.AuthUser{Id: "sub-1", Email: "new@example.com"},
		CreateData:   map[string]any{},
		IsNewRecord:  true,
	}
	if err := prepareOAuth2Auth(ev); err != nil {
		t.Fatalf("OAuth2 auth hook: %v", err)
	}
	if got, _ := ev.CreateData["username"].(string); got != "new" {
		t.Errorf("provisioned username = %q, want new", got)
	}

	// Blocked existing users are rejected.
	blocked := createUserRecord(t, app, "blockeduser", "secret123")
	blocked.Set("blocked", true)
	if err := app.SaveNoValidate(blocked); err != nil {
		t.Fatal(err)
	}
	ev = &core.RecordAuthWithOAuth2RequestEvent{
		RequestEvent: &core.RequestEvent{App: app},
		ProviderName: "oidc",
		OAuth2User:   &pbauth.AuthUser{Id: "sub-2", Email: "blocked@example.com"},
		Record:       blocked,
	}
	if err := prepareOAuth2Auth(ev); err == nil {
		t.Error("blocked user authenticated via OIDC hook")
	}

	// Disabled OIDC provider is rejected.
	set("auth_oidc", "disabled")
	ev = &core.RecordAuthWithOAuth2RequestEvent{
		RequestEvent: &core.RequestEvent{App: app},
		ProviderName: "oidc",
		OAuth2User:   &pbauth.AuthUser{Id: "sub-3", Email: "off@example.com"},
	}
	if err := prepareOAuth2Auth(ev); err == nil {
		t.Error("OIDC auth succeeded while disabled")
	}
	if err := prepareOAuth2Auth(&core.RecordAuthWithOAuth2RequestEvent{
		RequestEvent: &core.RequestEvent{App: app},
		ProviderName: "github",
		OAuth2User:   &pbauth.AuthUser{Id: "sub-4"},
	}); err == nil {
		t.Error("non-OIDC provider was accepted")
	}
}
