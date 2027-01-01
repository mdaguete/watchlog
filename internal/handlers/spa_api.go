package handlers

import (
	"context"
	"encoding/json"
	"fmt"
	"html"
	"log"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/mdaguete/watchlog/internal/auth"
	"github.com/mdaguete/watchlog/internal/db"
	"github.com/mdaguete/watchlog/internal/i18n"
	"github.com/mdaguete/watchlog/internal/mail"
	"github.com/mdaguete/watchlog/internal/tmdb"
)

// --- SPA API (JSON endpoints used by the PocketBase-SDK single page app) ---

func (h *Handler) oidcConfig() auth.OIDCConfig {
	return auth.OIDCConfig{
		Enabled:      h.DB.GetSetting("auth_oidc") == "enabled",
		Issuer:       h.DB.GetSetting("oidc_issuer"),
		ClientID:     h.DB.GetSetting("oidc_client_id"),
		ClientSecret: h.DB.GetSetting("oidc_client_secret"),
		DisplayName:  h.DB.GetSetting("oidc_display_name"),
	}
}

// syncAuthSettings mirrors the auth settings (including OIDC) into the
// PocketBase users collection.
func (h *Handler) syncAuthSettings() {
	cfg := h.oidcConfig()
	if err := auth.SyncPocketBase(h.DB.App(), h.DB.GetSetting("auth_registration") != "disabled", h.DB.GetSetting("auth_password") != "disabled", cfg.Enabled); err != nil {
		log.Printf("auth: failed to sync PocketBase auth settings: %v", err)
	}
	if err := auth.SyncOIDC(h.DB.App(), cfg); err != nil {
		log.Printf("auth: failed to sync OIDC settings: %v", err)
	}
}

func (h *Handler) APIStatus(w http.ResponseWriter, r *http.Request) {
	oidc := h.oidcConfig()
	writeJSON(w, http.StatusOK, map[string]any{
		"setup_complete":     h.DB.GetSetting("setup_complete") == "true",
		"auth_registration":  h.DB.GetSetting("auth_registration") != "disabled",
		"auth_password":      h.DB.GetSetting("auth_password") != "disabled",
		"auth_magic_link":    h.DB.GetSetting("auth_magic_link") != "disabled",
		"auth_oidc":          oidc.Enabled && oidc.Configured(),
		"oidc_display_name":  oidc.EffectiveDisplayName(),
		"auth_default_login": h.getDefaultLogin(),
		"tmdb_enabled":       h.TMDB != nil && h.TMDB.Enabled(),
	})
}

// APISetup handles the SPA first-run setup wizard (step 1: admin account,
// step 2: server/auth configuration).
func (h *Handler) APISetup(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Step                string `json:"step"`
		Username            string `json:"username"`
		Email               string `json:"email"`
		Password            string `json:"password"`
		PasswordConfirm     string `json:"password_confirm"`
		TMDBKey             string `json:"tmdb_key"`
		SMTPURL             string `json:"smtp_url"`
		WatchLogURL         string `json:"watchlog_url"`
		RegistrationEnabled *bool  `json:"registration_enabled"`
		PasswordEnabled     *bool  `json:"password_enabled"`
		MagicLinkEnabled    *bool  `json:"magic_link_enabled"`
		DefaultLogin        string `json:"default_login"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid body")
		return
	}
	switch req.Step {
	case "1":
		if h.DB.HasUsers() {
			writeError(w, http.StatusBadRequest, "setup already started")
			return
		}
		username := strings.TrimSpace(req.Username)
		email := strings.TrimSpace(req.Email)
		if username == "" || email == "" || len(req.Password) < 8 || req.Password != req.PasswordConfirm {
			writeError(w, http.StatusBadRequest, "invalid setup data")
			return
		}
		hash, err := auth.HashPassword(req.Password)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "hash failed")
			return
		}
		userID, err := h.DB.CreateUser(username, hash)
		if err != nil {
			writeError(w, http.StatusBadRequest, "could not create user")
			return
		}
		h.DB.UpdateUserEmail(userID, email)
		token := h.Sessions.Create(userID)
		log.Printf("ACTION: setup admin user=%q id=%d email=%q", username, userID, email)
		writeJSON(w, http.StatusOK, map[string]any{
			"token": token,
			"user":  map[string]any{"id": userID, "username": username, "email": email},
		})
	case "2":
		userID := h.requireAuth(w, r)
		if userID == 0 {
			return
		}
		if !h.isAdminUser(userID) {
			writeError(w, http.StatusForbidden, "forbidden")
			return
		}
		if key := strings.TrimSpace(req.TMDBKey); key != "" {
			h.DB.SetSetting("tmdb_api_key", key)
			h.TMDB = tmdb.NewClient(key)
		}
		if v := strings.TrimSpace(req.SMTPURL); v != "" {
			if _, err := mail.ParseURL(v); err != nil {
				writeError(w, http.StatusBadRequest, "invalid smtp_url")
				return
			}
			h.DB.SetSetting("smtp_url", v)
		}
		if v := strings.TrimSpace(req.WatchLogURL); v != "" {
			h.DB.SetSetting("watchlog_url", strings.TrimRight(v, "/"))
		}
		h.syncMailSettings()
		setBool := func(key string, val *bool) {
			if val == nil {
				return
			}
			if *val {
				h.DB.SetSetting(key, "enabled")
			} else {
				h.DB.SetSetting(key, "disabled")
			}
		}
		setBool("auth_registration", req.RegistrationEnabled)
		setBool("auth_password", req.PasswordEnabled)
		setBool("auth_magic_link", req.MagicLinkEnabled)
		if req.DefaultLogin == "password" || req.DefaultLogin == "magic" {
			h.DB.SetSetting("auth_default_login", req.DefaultLogin)
		}
		h.DB.SetSetting("setup_complete", "true")
		h.syncAuthSettings()
		log.Printf("ACTION: setup server configuration saved")
		writeJSON(w, http.StatusOK, map[string]any{"status": "ok"})
	default:
		writeError(w, http.StatusBadRequest, "invalid step")
	}
}

func (h *Handler) mailAvailable() bool {
	return h.getSMTPConfig().Configured() || mail.Configured(h.DB.App())
}

func (h *Handler) APIMagicLogin(w http.ResponseWriter, r *http.Request) {
	if h.DB.GetSetting("auth_magic_link") == "disabled" {
		writeError(w, http.StatusForbidden, "magic link login disabled")
		return
	}
	if !h.mailAvailable() {
		writeError(w, http.StatusServiceUnavailable, "smtp disabled")
		return
	}
	var req struct {
		Username string `json:"username"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid body")
		return
	}
	username := strings.TrimSpace(req.Username)
	if username == "" {
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
		return
	}
	user, err := h.DB.GetUserByUsername(username)
	if err != nil {
		// Also accept email as identity (same as password login).
		user, err = h.DB.GetUserByEmail(username)
		if err != nil && strings.ToLower(username) != username {
			user, err = h.DB.GetUserByEmail(strings.ToLower(username))
		}
	}
	if err != nil || user.Email == "" {
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
		return
	}
	token := auth.GenerateToken()
	expiresAt := time.Now().Add(time.Hour)
	if err := h.DB.CreateMagicLink(token, user.ID, "login", expiresAt); err != nil {
		writeError(w, http.StatusInternalServerError, "could not create link")
		return
	}
	// Use a path-based link; the server redirects it to the SPA hash route.
	// This survives email click trackers that strip URL fragments and keeps
	// compatibility with legacy /auth/magic links.
	magicURL := h.publicURL(r, "/magic-login?token="+url.QueryEscape(token))
	lang := h.getLang(r, 0)
	body := fmt.Sprintf(`<p>%s</p><p><a href="%s">%s</a></p>`,
		html.EscapeString(i18n.T(lang, "magic.title")),
		html.EscapeString(magicURL),
		html.EscapeString(magicURL))
	if err := h.sendMail(user.Email, i18n.T(lang, "email.magic_subject"), body); err != nil {
		log.Printf("failed to send magic link email to %s: %v", user.Email, err)
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (h *Handler) APIMagicAuth(w http.ResponseWriter, r *http.Request) {
	token := r.URL.Query().Get("token")
	userID, purpose, ok := h.DB.GetMagicLink(token)
	if !ok || purpose != "login" {
		writeError(w, http.StatusBadRequest, "invalid token")
		return
	}
	h.DB.DeleteMagicLink(token)
	sessionToken := h.Sessions.Create(userID)
	user, _ := h.DB.GetUserByID(userID)
	writeJSON(w, http.StatusOK, map[string]any{
		"token": sessionToken,
		"user":  map[string]any{"id": userID, "username": user.Username, "email": user.Email},
	})
}

func (h *Handler) APIInviteGet(w http.ResponseWriter, r *http.Request) {
	email, ok := h.DB.GetInvitation(r.URL.Query().Get("token"))
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid invitation")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"email": email})
}

func (h *Handler) APIInviteAccept(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Token    string `json:"token"`
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid body")
		return
	}
	email, ok := h.DB.GetInvitation(req.Token)
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid invitation")
		return
	}
	username := strings.TrimSpace(req.Username)
	if username == "" {
		writeError(w, http.StatusBadRequest, "username required")
		return
	}
	passwordHash := ""
	if req.Password != "" {
		if len(req.Password) < 8 {
			writeError(w, http.StatusBadRequest, "password too short")
			return
		}
		hash, err := auth.HashPassword(req.Password)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "hash failed")
			return
		}
		passwordHash = hash
	}
	newID, err := h.DB.CreateUser(username, passwordHash)
	if err != nil {
		writeError(w, http.StatusBadRequest, "username taken")
		return
	}
	h.DB.UpdateUserEmail(newID, email)
	h.DB.AcceptInvitation(req.Token)
	sessionToken := h.Sessions.Create(newID)
	log.Printf("ACTION: invitation accepted user=%q id=%d", username, newID)
	writeJSON(w, http.StatusOK, map[string]any{
		"token": sessionToken,
		"user":  map[string]any{"id": newID, "username": username, "email": email},
	})
}

func (h *Handler) meData(userID int64) map[string]any {
	user, _ := h.DB.GetUserByID(userID)
	keys, _ := h.DB.GetUserAPIKeys(userID)
	if keys == nil {
		keys = []db.APIKey{}
	}
	return map[string]any{
		"id":       userID,
		"username": user.Username,
		"email":    user.Email,
		"lang":     h.DB.GetUserLang(userID),
		"theme":    h.DB.GetUserTheme(userID),
		"region":   h.DB.GetUserRegion(userID),
		"is_admin": h.isAdminUser(userID),
		"api_keys": keys,
	}
}

func (h *Handler) APIMeGet(w http.ResponseWriter, r *http.Request) {
	userID := h.requireAuth(w, r)
	if userID == 0 {
		return
	}
	writeJSON(w, http.StatusOK, h.meData(userID))
}

func (h *Handler) APIMeSave(w http.ResponseWriter, r *http.Request) {
	userID := h.requireAuth(w, r)
	if userID == 0 {
		return
	}
	var req struct {
		Lang   string `json:"lang"`
		Theme  string `json:"theme"`
		Region string `json:"region"`
		Email  string `json:"email"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid body")
		return
	}
	if req.Lang == "es" || req.Lang == "en" {
		h.DB.SetUserLang(userID, req.Lang)
	}
	if req.Theme == "light" || req.Theme == "dark" || req.Theme == "system" || req.Theme == "ios" {
		h.DB.SetUserTheme(userID, req.Theme)
	}
	if region := strings.ToUpper(strings.TrimSpace(req.Region)); len(region) == 2 {
		h.DB.SetUserRegion(userID, region)
	}
	if email := strings.TrimSpace(req.Email); email != "" || req.Email == "" {
		if email == "" || strings.Contains(email, "@") {
			h.DB.UpdateUserEmail(userID, email)
		}
	}
	writeJSON(w, http.StatusOK, h.meData(userID))
}

func (h *Handler) APIContinueWatchingJSON(w http.ResponseWriter, r *http.Request) {
	userID := h.requireAuth(w, r)
	if userID == 0 {
		return
	}
	page := 1
	fmt.Sscanf(r.URL.Query().Get("page"), "%d", &page)
	if page < 1 {
		page = 1
	}
	offset := (page - 1) * 5
	items, _ := h.DB.GetContinueWatching(userID, 5, offset)
	if items == nil {
		items = []db.ContinueWatchingItem{}
	}
	newSeasons, _ := h.DB.GetNewSeasons(userID)
	if newSeasons == nil {
		newSeasons = []db.ContinueWatchingItem{}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"items":       items,
		"new_seasons": newSeasons,
		"page":        page,
		"has_more":    len(items) == 5,
	})
}

func (h *Handler) APIUpcomingJSON(w http.ResponseWriter, r *http.Request) {
	userID := h.requireAuth(w, r)
	if userID == 0 {
		return
	}
	cached, _ := h.DB.GetUpcomingCacheForUser(userID)
	if cached == nil {
		cached = []db.CachedUpcoming{}
	}
	writeJSON(w, http.StatusOK, cached)
}

func (h *Handler) APITimelineJSON(w http.ResponseWriter, r *http.Request) {
	userID := h.requireAuth(w, r)
	if userID == 0 {
		return
	}
	before := r.URL.Query().Get("before")
	from := r.URL.Query().Get("from")
	to := r.URL.Query().Get("to")
	limit := 200
	fmt.Sscanf(r.URL.Query().Get("limit"), "%d", &limit)
	if limit <= 0 || limit > 1000 {
		limit = 200
	}
	var items []db.TimelineItem
	if from != "" && to != "" {
		items, _ = h.DB.GetTimelineItemsForRange(userID, from, to)
	} else {
		items, _ = h.DB.GetTimelineItems(userID, before, limit)
	}
	if items == nil {
		items = []db.TimelineItem{}
	}
	years, _ := h.DB.GetTimelineYears(userID)
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "years": years})
}

func (h *Handler) APICalendarJSON(w http.ResponseWriter, r *http.Request) {
	userID := h.requireAuth(w, r)
	if userID == 0 {
		return
	}
	cur, err := time.ParseInLocation("2006-01", r.URL.Query().Get("month"), time.Local)
	if err != nil {
		now := time.Now()
		cur = time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.Local)
	}
	firstOfMonth := time.Date(cur.Year(), cur.Month(), 1, 0, 0, 0, 0, time.Local)
	nextMonth := firstOfMonth.AddDate(0, 1, 0)
	lastOfMonth := nextMonth.AddDate(0, 0, -1)
	items, _ := h.DB.GetWatchedItemsInRange(userID, firstOfMonth.Format("2006-01-02"), lastOfMonth.Format("2006-01-02"))
	if items == nil {
		items = []db.CalendarItem{}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"month": firstOfMonth.Format("2006-01"),
		"prev":  firstOfMonth.AddDate(0, -1, 0).Format("2006-01"),
		"next":  nextMonth.Format("2006-01"),
		"items": items,
		"today": time.Now().Format("2006-01-02"),
	})
}

func (h *Handler) APITMDBSearch(w http.ResponseWriter, r *http.Request) {
	userID := h.requireAuth(w, r)
	if userID == 0 {
		return
	}
	query := strings.TrimSpace(r.URL.Query().Get("q"))
	shows, _ := h.DB.SearchShows(query)
	movies, _ := h.DB.SearchMovies(query)
	resp := map[string]any{
		"shows":        shows,
		"movies":       movies,
		"tmdb_shows":   []tmdb.ShowResult{},
		"tmdb_movies":  []tmdb.MovieResult{},
		"tmdb_enabled": h.TMDB != nil && h.TMDB.Enabled(),
	}
	if query != "" && h.TMDB != nil && h.TMDB.Enabled() {
		have := map[int]bool{}
		for _, s := range shows {
			if s.TMDBID > 0 {
				have[s.TMDBID] = true
			}
		}
		for _, m := range movies {
			if m.TMDBID > 0 {
				have[m.TMDBID] = true
			}
		}
		const maxTMDB = 12
		if tv, err := h.TMDB.SearchTV(query); err == nil {
			var add []tmdb.ShowResult
			for _, s := range tv {
				if !have[s.ID] {
					add = append(add, s)
				}
				if len(add) >= maxTMDB {
					break
				}
			}
			resp["tmdb_shows"] = add
		}
		if mv, err := h.TMDB.SearchMovie(query); err == nil {
			var add []tmdb.MovieResult
			for _, m := range mv {
				if !have[m.ID] {
					add = append(add, m)
				}
				if len(add) >= maxTMDB {
					break
				}
			}
			resp["tmdb_movies"] = add
		}
	}
	writeJSON(w, http.StatusOK, resp)
}

func (h *Handler) apiAdminData() map[string]any {
	oidc := h.oidcConfig()
	data := map[string]any{
		"watchlog_url":         h.DB.GetSetting("watchlog_url"),
		"registration_enabled": h.DB.GetSetting("auth_registration") != "disabled",
		"password_enabled":     h.DB.GetSetting("auth_password") != "disabled",
		"magic_link_enabled":   h.DB.GetSetting("auth_magic_link") != "disabled",
		"auth_oidc_enabled":    oidc.Enabled,
		"oidc_issuer":          oidc.Issuer,
		"oidc_client_id":       oidc.ClientID,
		"oidc_display_name":    oidc.DisplayName,
		"oidc_groups_claim":    h.DB.GetSetting("oidc_groups_claim"),
		"oidc_admin_groups":    h.DB.GetSetting("oidc_admin_groups"),
		"default_login":        h.getDefaultLogin(),
	}
	if oidc.ClientSecret != "" {
		data["oidc_client_secret_set"] = true
		hint := "••••"
		if len(oidc.ClientSecret) >= 4 {
			hint += oidc.ClientSecret[len(oidc.ClientSecret)-4:]
		}
		data["oidc_client_secret_hint"] = hint
	}
	tmdbKey := h.DB.GetSetting("tmdb_api_key")
	if tmdbKey != "" {
		data["tmdb_key_set"] = true
		if len(tmdbKey) >= 4 {
			data["tmdb_key_hint"] = "••••" + tmdbKey[len(tmdbKey)-4:]
		}
	}
	smtpURL := h.DB.GetSetting("smtp_url")
	if smtpURL != "" {
		if cfg, err := mail.ParseURL(smtpURL); err == nil {
			data["smtp_configured"] = true
			data["smtp_display"] = mail.FormatURL(cfg)
		}
	}
	users, _ := h.DB.ListAllUsers()
	invites, _ := h.DB.ListPendingInvitations()
	data["users"] = users
	data["pending_invites"] = invites
	return data
}

func (h *Handler) APIAdminGet(w http.ResponseWriter, r *http.Request) {
	if h.requireAdmin(w, r) == 0 {
		return
	}
	writeJSON(w, http.StatusOK, h.apiAdminData())
}

func (h *Handler) APIAdminSave(w http.ResponseWriter, r *http.Request) {
	if h.requireAdmin(w, r) == 0 {
		return
	}
	var req struct {
		TMDBKey          string  `json:"tmdb_key"`
		SMTPURL          string  `json:"smtp_url"`
		WatchLogURL      string  `json:"watchlog_url"`
		Registration     *bool   `json:"registration_enabled"`
		Password         *bool   `json:"password_enabled"`
		MagicLink        *bool   `json:"magic_link_enabled"`
		DefaultLogin     string  `json:"default_login"`
		OIDCEnabled      *bool   `json:"oidc_enabled"`
		OIDCIssuer       string  `json:"oidc_issuer"`
		OIDCClientID     string  `json:"oidc_client_id"`
		OIDCClientSecret string  `json:"oidc_client_secret"`
		OIDCDisplayName  string  `json:"oidc_display_name"`
		OIDCGroupsClaim  *string `json:"oidc_groups_claim"`
		OIDCAdminGroups  *string `json:"oidc_admin_groups"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid body")
		return
	}

	// Validate the OIDC candidate before mutating any setting.
	oidcCfg := h.oidcConfig()
	if req.OIDCEnabled != nil {
		oidcCfg.Enabled = *req.OIDCEnabled
	}
	if v := strings.TrimSpace(req.OIDCIssuer); v != "" {
		oidcCfg.Issuer = auth.NormalizeOIDCIssuer(v)
	}
	if v := strings.TrimSpace(req.OIDCClientID); v != "" {
		oidcCfg.ClientID = v
	}
	if req.OIDCClientSecret != "" {
		oidcCfg.ClientSecret = req.OIDCClientSecret
	}
	if v := strings.TrimSpace(req.OIDCDisplayName); v != "" {
		oidcCfg.DisplayName = v
	}
	if oidcCfg.Enabled {
		if !oidcCfg.Configured() {
			writeError(w, http.StatusBadRequest, "OIDC configuration incomplete: issuer, client_id and client_secret are required")
			return
		}
		if _, err := auth.DiscoverOIDC(context.Background(), oidcCfg.Issuer); err != nil {
			writeError(w, http.StatusBadRequest, "OIDC discovery failed: "+err.Error())
			return
		}
	}
	if strings.TrimSpace(req.TMDBKey) != "" {
		key := strings.TrimSpace(req.TMDBKey)
		h.DB.SetSetting("tmdb_api_key", key)
		h.TMDB = tmdb.NewClient(key)
	}
	if v := strings.TrimSpace(req.SMTPURL); v != "" {
		if _, err := mail.ParseURL(v); err != nil {
			writeError(w, http.StatusBadRequest, "invalid smtp_url")
			return
		}
		h.DB.SetSetting("smtp_url", v)
	}
	if v := strings.TrimSpace(req.WatchLogURL); v != "" {
		h.DB.SetSetting("watchlog_url", strings.TrimRight(v, "/"))
	}
	h.syncMailSettings()
	setBool := func(key string, val *bool) {
		if val == nil {
			return
		}
		if *val {
			h.DB.SetSetting(key, "enabled")
		} else {
			h.DB.SetSetting(key, "disabled")
		}
	}
	setBool("auth_registration", req.Registration)
	setBool("auth_password", req.Password)
	setBool("auth_magic_link", req.MagicLink)
	if req.DefaultLogin == "password" || req.DefaultLogin == "magic" {
		h.DB.SetSetting("auth_default_login", req.DefaultLogin)
	}
	setBool("auth_oidc", req.OIDCEnabled)
	if v := strings.TrimSpace(req.OIDCIssuer); v != "" {
		h.DB.SetSetting("oidc_issuer", auth.NormalizeOIDCIssuer(v))
	}
	if v := strings.TrimSpace(req.OIDCClientID); v != "" {
		h.DB.SetSetting("oidc_client_id", v)
	}
	if req.OIDCClientSecret != "" {
		h.DB.SetSetting("oidc_client_secret", req.OIDCClientSecret)
	}
	if v := strings.TrimSpace(req.OIDCDisplayName); v != "" {
		h.DB.SetSetting("oidc_display_name", v)
	}
	if req.OIDCGroupsClaim != nil {
		claim := strings.TrimSpace(*req.OIDCGroupsClaim)
		if claim == "" {
			claim = "groups"
		}
		h.DB.SetSetting("oidc_groups_claim", claim)
	}
	if req.OIDCAdminGroups != nil {
		h.DB.SetSetting("oidc_admin_groups", strings.TrimSpace(*req.OIDCAdminGroups))
	}
	h.syncAuthSettings()
	writeJSON(w, http.StatusOK, h.apiAdminData())
}

func (h *Handler) APIAdminInvite(w http.ResponseWriter, r *http.Request) {
	userID := h.requireAdmin(w, r)
	if userID == 0 {
		return
	}
	var req struct {
		Email string `json:"email"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid body")
		return
	}
	email := strings.TrimSpace(req.Email)
	if email == "" || !strings.Contains(email, "@") || strings.Contains(email, " ") {
		writeError(w, http.StatusBadRequest, "invalid email")
		return
	}
	if _, err := h.DB.GetUserByEmail(email); err == nil {
		writeError(w, http.StatusBadRequest, "email already exists")
		return
	}
	token := auth.GenerateToken()
	expiresAt := time.Now().Add(24 * time.Hour)
	if _, err := h.DB.CreateInvitation(email, token, expiresAt); err != nil {
		writeError(w, http.StatusInternalServerError, "could not create invitation")
		return
	}
	inviteURL := h.getWatchLogURL() + "/invite?token=" + token
	lang := h.getLang(r, userID)
	if smtpCfg := h.getSMTPConfig(); smtpCfg.Configured() {
		body := fmt.Sprintf(`<p>%s</p><p><a href="%s">%s</a></p>`,
			html.EscapeString(i18n.T(lang, "invite.email_body")),
			html.EscapeString(inviteURL),
			html.EscapeString(inviteURL))
		if err := h.sendMail(email, i18n.T(lang, "email.invite_subject"), body); err != nil {
			log.Printf("failed to send invitation email to %s: %v", email, err)
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"invite_link": inviteURL})
}

func (h *Handler) APIAdminRevokeInvite(w http.ResponseWriter, r *http.Request) {
	if h.requireAdmin(w, r) == 0 {
		return
	}
	id, ok := h.parsePathID(w, r, "id")
	if !ok {
		return
	}
	h.DB.RevokeInvitation(id)
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (h *Handler) APIAdminToggleBlock(w http.ResponseWriter, r *http.Request) {
	if h.requireAdmin(w, r) == 0 {
		return
	}
	targetID, ok := h.parsePathID(w, r, "id")
	if !ok {
		return
	}
	if targetID == 1 || h.DB.IsUserAdmin(targetID) {
		writeError(w, http.StatusBadRequest, "cannot block admin")
		return
	}
	blocked := h.DB.IsUserBlocked(targetID)
	h.DB.SetUserBlocked(targetID, !blocked)
	writeJSON(w, http.StatusOK, map[string]any{"blocked": !blocked})
}

func (h *Handler) APIAdminDeleteUser(w http.ResponseWriter, r *http.Request) {
	if h.requireAdmin(w, r) == 0 {
		return
	}
	targetID, ok := h.parsePathID(w, r, "id")
	if !ok {
		return
	}
	if targetID == 1 || h.DB.IsUserAdmin(targetID) {
		writeError(w, http.StatusBadRequest, "cannot delete admin")
		return
	}
	h.DB.DeleteUser(targetID)
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}
