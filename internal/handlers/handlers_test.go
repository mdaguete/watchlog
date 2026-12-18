package handlers

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/mdaguete/watchlog/internal/auth"
	"github.com/mdaguete/watchlog/internal/db"
)

func newTestHandler(t *testing.T) (*Handler, int64, string) {
	t.Helper()
	f, err := os.CreateTemp("", "watchlog-handler-test-*.db")
	if err != nil {
		t.Fatal(err)
	}
	f.Close()
	t.Cleanup(func() { os.Remove(f.Name()) })

	database, err := db.New(f.Name())
	if err != nil {
		t.Fatalf("db.New: %v", err)
	}
	t.Cleanup(func() { database.Close() })

	sessions := auth.NewSessionStore(database)
	h := New(database, nil, sessions, os.TempDir())

	// Create test user
	hash, _ := auth.HashPassword("test123")
	userID, _ := database.CreateUser("testuser", hash)

	// Create session
	token := sessions.Create(userID)

	return h, userID, token
}

func authedRequest(method, path, token string, body []byte) *http.Request {
	var req *http.Request
	if body != nil {
		req = httptest.NewRequest(method, path, bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
	} else {
		req = httptest.NewRequest(method, path, nil)
	}
	req.AddCookie(&http.Cookie{Name: auth.SessionCookieName, Value: token})
	return req
}
