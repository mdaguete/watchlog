package handlers

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestSPIAPIMeSave_iOSTheme(t *testing.T) {
	h, userID, token := newTestHandler(t)

	req := bearerRequest("POST", "/api/me", token, map[string]any{"theme": "ios"})
	w := httptest.NewRecorder()
	h.APIMeSave(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("APIMeSave status = %d body=%s", w.Code, w.Body.String())
	}
	if got := h.DB.GetUserTheme(userID); got != "ios" {
		t.Errorf("theme = %q, want ios", got)
	}
	var resp map[string]any
	decodeJSON(t, w, &resp)
	if resp["theme"] != "ios" {
		t.Errorf("response theme = %v, want ios", resp["theme"])
	}

	req = bearerRequest("GET", "/api/me", token, nil)
	w = httptest.NewRecorder()
	h.APIMeGet(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("APIMeGet status = %d", w.Code)
	}
	decodeJSON(t, w, &resp)
	if resp["theme"] != "ios" {
		t.Errorf("GET theme = %v, want ios", resp["theme"])
	}
}
