package auth

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

type errTokenStore struct{}

func (errTokenStore) CreateAuthToken(userID int64) (string, error) {
	return "", errors.New("create failed")
}
func (errTokenStore) ValidateAuthToken(token string) (int64, bool) { return 0, false }
func (errTokenStore) DeleteAuthToken(token string) error {
	return errors.New("delete failed")
}

func TestSessionStoreErrorPaths(t *testing.T) {
	store := NewSessionStore(errTokenStore{})
	if tok := store.Create(1); tok != "" {
		t.Errorf("Create on error = %q, want empty", tok)
	}
	store.Delete("tok") // should log and not panic
}

func TestGetSessionTokenBearer(t *testing.T) {
	req := httptest.NewRequest("GET", "/", nil)
	req.Header.Set("Authorization", "bearer   abc123  ")
	if got := GetSessionToken(req); got != "abc123" {
		t.Errorf("GetSessionToken bearer = %q, want abc123", got)
	}
	req.Header.Set("Authorization", "Bearer ")
	if got := GetSessionToken(req); got != "" {
		t.Errorf("short bearer = %q, want empty", got)
	}
	req.Header.Set("Authorization", "Basic xyz")
	req.AddCookie(&http.Cookie{Name: SessionCookieName, Value: "cookie-tok"})
	if got := GetSessionToken(req); got != "cookie-tok" {
		t.Errorf("fallback cookie = %q, want cookie-tok", got)
	}
}
