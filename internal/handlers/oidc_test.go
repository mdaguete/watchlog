package handlers

import (
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/mdaguete/watchlog/internal/auth"
)

func TestSPIAPIOIDCAdminAndStatus(t *testing.T) {
	h, _, token := newTestHandler(t)
	h.DB.SetSetting("setup_complete", "true")

	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/.well-known/openid-configuration" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"issuer": "` + srv.URL + `",
			"authorization_endpoint": "` + srv.URL + `/authorize",
			"token_endpoint": "` + srv.URL + `/token",
			"userinfo_endpoint": "` + srv.URL + `/userinfo",
			"jwks_uri": "` + srv.URL + `/jwks"
		}`))
	}))
	defer srv.Close()

	status := func() map[string]any {
		w := httptest.NewRecorder()
		h.APIStatus(w, httptest.NewRequest("GET", "/api/status", nil))
		var out map[string]any
		decodeJSON(t, w, &out)
		return out
	}
	if got := status()["auth_oidc"]; got != false {
		t.Fatalf("auth_oidc initially = %v, want false", got)
	}

	// Enabling with incomplete config is rejected without saving.
	w := httptest.NewRecorder()
	h.APIAdminSave(w, bearerRequest("POST", "/api/admin", token, map[string]any{
		"oidc_enabled": true,
	}))
	if w.Code != http.StatusBadRequest {
		t.Fatalf("incomplete OIDC status = %d body=%s", w.Code, w.Body.String())
	}
	if h.DB.GetSetting("auth_oidc") == "enabled" {
		t.Error("incomplete OIDC config should not be saved as enabled")
	}

	// Discovery failure is rejected without saving.
	w = httptest.NewRecorder()
	h.APIAdminSave(w, bearerRequest("POST", "/api/admin", token, map[string]any{
		"oidc_enabled":       true,
		"oidc_issuer":        "http://127.0.0.1:1",
		"oidc_client_id":     "watchlog",
		"oidc_client_secret": "super-secret",
	}))
	if w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), "OIDC discovery failed") {
		t.Fatalf("bad OIDC discovery status = %d body=%s", w.Code, w.Body.String())
	}

	// Valid OIDC configuration saves settings and syncs the users collection.
	w = httptest.NewRecorder()
	h.APIAdminSave(w, bearerRequest("POST", "/api/admin", token, map[string]any{
		"oidc_enabled":       true,
		"oidc_issuer":        srv.URL + "/.well-known/openid-configuration",
		"oidc_client_id":     "watchlog",
		"oidc_client_secret": "super-secret",
		"oidc_display_name":  "PocketID",
		"oidc_groups_claim":  "roles",
		"oidc_admin_groups":  "watchlog-admins, devs",
	}))
	if w.Code != http.StatusOK {
		t.Fatalf("OIDC admin save status = %d body=%s", w.Code, w.Body.String())
	}
	if h.DB.GetSetting("oidc_issuer") != srv.URL || h.DB.GetSetting("oidc_client_id") != "watchlog" ||
		h.DB.GetSetting("oidc_client_secret") != "super-secret" || h.DB.GetSetting("auth_oidc") != "enabled" {
		t.Error("OIDC settings not saved")
	}
	col, err := h.DB.App().FindCollectionByNameOrId("users")
	if err != nil {
		t.Fatal(err)
	}
	if !col.OAuth2.Enabled || len(col.OAuth2.Providers) != 1 || col.OAuth2.Providers[0].DisplayName != "PocketID" {
		t.Errorf("OIDC provider not synced: %+v", col.OAuth2)
	}
	st := status()
	if st["auth_oidc"] != true || st["oidc_display_name"] != "PocketID" {
		t.Errorf("status OIDC fields = %v / %v", st["auth_oidc"], st["oidc_display_name"])
	}

	// Admin GET exposes a hint but never the client secret.
	w = httptest.NewRecorder()
	h.APIAdminGet(w, bearerRequest("GET", "/api/admin", token, nil))
	if w.Code != http.StatusOK {
		t.Fatalf("admin get status = %d", w.Code)
	}
	if strings.Contains(w.Body.String(), "super-secret") {
		t.Error("admin GET leaked the OIDC client secret")
	}
	var admin map[string]any
	decodeJSON(t, w, &admin)
	if admin["auth_oidc_enabled"] != true || admin["oidc_client_secret_set"] != true {
		t.Errorf("admin OIDC fields = %v", admin)
	}
	if admin["oidc_groups_claim"] != "roles" || admin["oidc_admin_groups"] != "watchlog-admins, devs" {
		t.Errorf("admin OIDC groups fields = %v / %v", admin["oidc_groups_claim"], admin["oidc_admin_groups"])
	}
	if hint, _ := admin["oidc_client_secret_hint"].(string); !strings.HasSuffix(hint, "cret") {
		t.Errorf("secret hint = %q", hint)
	}

	// Disabling turns the provider off in PocketBase.
	w = httptest.NewRecorder()
	h.APIAdminSave(w, bearerRequest("POST", "/api/admin", token, map[string]any{
		"oidc_enabled": false,
	}))
	if w.Code != http.StatusOK {
		t.Fatalf("OIDC disable status = %d body=%s", w.Code, w.Body.String())
	}
	col, _ = h.DB.App().FindCollectionByNameOrId("users")
	if col.OAuth2.Enabled || len(col.OAuth2.Providers) != 0 {
		t.Error("OIDC provider should be disabled")
	}
	if st := status(); st["auth_oidc"] != false {
		t.Errorf("auth_oidc after disable = %v", st["auth_oidc"])
	}
}

func TestOIDCAdminFlagGrantsAdminAccess(t *testing.T) {
	h, _, adminToken := newTestHandler(t)
	hash, _ := auth.HashPassword("pass1234")
	uid, err := h.DB.CreateUser("oidcadmin", hash)
	if err != nil {
		t.Fatal(err)
	}
	userToken := h.Sessions.Create(uid)

	// Non-admin user is rejected from admin endpoints.
	w := httptest.NewRecorder()
	h.APIAdminGet(w, bearerRequest("GET", "/api/admin", userToken, nil))
	if w.Code != http.StatusForbidden {
		t.Fatalf("non-admin admin get status = %d, want 403", w.Code)
	}

	// OIDC group mapping sets is_admin; /api/me reports it and admin endpoints
	// become accessible.
	h.DB.SetUserAdmin(uid, true)
	w = httptest.NewRecorder()
	h.APIMeGet(w, bearerRequest("GET", "/api/me", userToken, nil))
	if w.Code != http.StatusOK {
		t.Fatalf("me status = %d body=%s", w.Code, w.Body.String())
	}
	var me map[string]any
	decodeJSON(t, w, &me)
	if me["is_admin"] != true {
		t.Errorf("is_admin = %v, want true", me["is_admin"])
	}
	w = httptest.NewRecorder()
	h.APIAdminGet(w, bearerRequest("GET", "/api/admin", userToken, nil))
	if w.Code != http.StatusOK {
		t.Fatalf("admin get as OIDC admin status = %d body=%s", w.Code, w.Body.String())
	}

	// Admins cannot be blocked or deleted.
	w = httptest.NewRecorder()
	req := bearerRequest("POST", "/api/admin/users/"+strconv.FormatInt(uid, 10)+"/block", adminToken, nil)
	req.SetPathValue("id", strconv.FormatInt(uid, 10))
	h.APIAdminToggleBlock(w, req)
	if w.Code != http.StatusBadRequest {
		t.Errorf("block admin status = %d, want 400", w.Code)
	}
	w = httptest.NewRecorder()
	req = bearerRequest("DELETE", "/api/admin/users/"+strconv.FormatInt(uid, 10), adminToken, nil)
	req.SetPathValue("id", strconv.FormatInt(uid, 10))
	h.APIAdminDeleteUser(w, req)
	if w.Code != http.StatusBadRequest {
		t.Errorf("delete admin status = %d, want 400", w.Code)
	}

	// The admin list exposes the is_admin flag.
	users, err := h.DB.ListAllUsers()
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, u := range users {
		if u.ID == uid {
			found = true
			if !u.IsAdmin {
				t.Error("ListAllUsers is_admin = false for OIDC admin")
			}
		}
	}
	if !found {
		t.Error("created admin user not listed")
	}
}
