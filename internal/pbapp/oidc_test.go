package pbapp

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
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

func TestOIDCEmailLinkingAndAdminGroups(t *testing.T) {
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
	set("auth_oidc", "enabled")
	set("oidc_admin_groups", "watchlog-admins, devs")

	usersCol, _ := app.FindCollectionByNameOrId("users")
	root := core.NewRecord(usersCol)
	root.Id = "1"
	root.Set("username", "root")
	root.SetEmail("root@example.com")
	root.SetPassword("secret123")
	if err := app.Save(root); err != nil {
		t.Fatalf("create root user: %v", err)
	}
	existing := createUserRecord(t, app, "existing", "secret123")
	existingEmail := existing.Email()

	// Existing account is linked by email even if the IdP email isn't marked
	// verified (AuthUser.Email empty, raw email claim present) and the existing
	// password is preserved (record marked verified).
	ev := &core.RecordAuthWithOAuth2RequestEvent{
		RequestEvent: &core.RequestEvent{App: app},
		ProviderName: "oidc",
		OAuth2User: &pbauth.AuthUser{
			Id:      "sub-existing",
			RawUser: map[string]any{"email": strings.ToUpper(existingEmail)},
		},
		CreateData:  map[string]any{},
		IsNewRecord: true,
	}
	if err := prepareOAuth2Auth(ev); err != nil {
		t.Fatalf("prepareOAuth2Auth email link: %v", err)
	}
	if ev.Record == nil || ev.Record.Id != existing.Id || ev.IsNewRecord {
		t.Fatalf("existing user not linked by email: record=%v isNew=%v", ev.Record, ev.IsNewRecord)
	}
	if !ev.Record.Verified() {
		t.Error("linked existing user should be marked verified")
	}

	// Blocked account matched by email is rejected.
	blocked := createUserRecord(t, app, "blocked2", "secret123")
	blocked.Set("blocked", true)
	if err := app.SaveNoValidate(blocked); err != nil {
		t.Fatal(err)
	}
	ev = &core.RecordAuthWithOAuth2RequestEvent{
		RequestEvent: &core.RequestEvent{App: app},
		ProviderName: "oidc",
		OAuth2User: &pbauth.AuthUser{
			Id:      "sub-blocked",
			RawUser: map[string]any{"email": blocked.Email()},
		},
		IsNewRecord: true,
	}
	if err := prepareOAuth2Auth(ev); err == nil {
		t.Error("blocked user matched by email was accepted")
	}

	// New user in an admin group gets is_admin=true in CreateData.
	ev = &core.RecordAuthWithOAuth2RequestEvent{
		RequestEvent: &core.RequestEvent{App: app},
		ProviderName: "oidc",
		OAuth2User: &pbauth.AuthUser{
			Id:      "sub-admin",
			Email:   "admin@example.com",
			RawUser: map[string]any{"groups": []any{"users", "watchlog-admins"}},
		},
		CreateData:  map[string]any{},
		IsNewRecord: true,
	}
	ev.ProviderName = "oidc"
	if err := prepareOAuth2Auth(ev); err != nil {
		t.Fatalf("prepareOAuth2Auth admin group: %v", err)
	}
	if got, _ := ev.CreateData["is_admin"].(bool); !got {
		t.Errorf("new admin-group user is_admin = %v, want true", ev.CreateData["is_admin"])
	}

	// Existing user admin status follows the groups claim on each login.
	ev = &core.RecordAuthWithOAuth2RequestEvent{
		RequestEvent: &core.RequestEvent{App: app},
		ProviderName: "oidc",
		OAuth2User: &pbauth.AuthUser{
			Id:      "sub-existing",
			Email:   existingEmail,
			RawUser: map[string]any{"groups": []string{"devs"}},
		},
		Record: existing,
	}
	if err := prepareOAuth2Auth(ev); err != nil {
		t.Fatalf("prepareOAuth2Auth grant admin: %v", err)
	}
	if !existing.GetBool("is_admin") {
		t.Error("existing user in admin group should be admin")
	}
	ev.OAuth2User.RawUser = map[string]any{"groups": []any{"users"}}
	if err := prepareOAuth2Auth(ev); err != nil {
		t.Fatalf("prepareOAuth2Auth revoke admin: %v", err)
	}
	if existing.GetBool("is_admin") {
		t.Error("existing user outside admin groups should not be admin")
	}

	// Legacy admin (id 1) is never demoted.
	ev = &core.RecordAuthWithOAuth2RequestEvent{
		RequestEvent: &core.RequestEvent{App: app},
		ProviderName: "oidc",
		OAuth2User: &pbauth.AuthUser{
			Id:      "sub-root",
			Email:   root.Email(),
			RawUser: map[string]any{"groups": []string{"users"}},
		},
		Record: root,
	}
	if err := prepareOAuth2Auth(ev); err != nil {
		t.Fatalf("prepareOAuth2Auth root: %v", err)
	}
	if !root.GetBool("is_admin") {
		t.Error("legacy admin id 1 should remain admin")
	}

	// Custom groups claim name and space-delimited string values.
	set("oidc_groups_claim", "roles")
	set("oidc_admin_groups", "admins")
	ev = &core.RecordAuthWithOAuth2RequestEvent{
		RequestEvent: &core.RequestEvent{App: app},
		ProviderName: "oidc",
		OAuth2User: &pbauth.AuthUser{
			Id:      "sub-custom",
			Email:   "custom@example.com",
			RawUser: map[string]any{"roles": "user admins"},
		},
		CreateData:  map[string]any{},
		IsNewRecord: true,
	}
	if err := prepareOAuth2Auth(ev); err != nil {
		t.Fatalf("prepareOAuth2Auth custom claim: %v", err)
	}
	if got, _ := ev.CreateData["is_admin"].(bool); !got {
		t.Error("custom claim groups did not grant admin")
	}
}
