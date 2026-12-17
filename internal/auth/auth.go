package auth

import (
	"crypto/rand"
	"encoding/hex"
	"log"
	"net/http"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"
)

const (
	SessionCookieName = "watchlog_session"
	SessionDuration   = 30 * 24 * time.Hour // 30 days
)

// TokenStore defines the auth token persistence backed by PocketBase's auth
// collection. Implemented by *db.DB to avoid circular imports.
type TokenStore interface {
	CreateAuthToken(userID int64) (string, error)
	ValidateAuthToken(token string) (int64, bool)
	DeleteAuthToken(token string) error
}

type SessionStore struct {
	store TokenStore
}

func NewSessionStore(store TokenStore) *SessionStore {
	return &SessionStore{store: store}
}

func HashPassword(password string) (string, error) {
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	return string(hash), err
}

func CheckPassword(hash, password string) bool {
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)) == nil
}

func (s *SessionStore) Create(userID int64) string {
	token, err := s.store.CreateAuthToken(userID)
	if err != nil {
		log.Printf("auth token create error: %v", err)
		return ""
	}
	return token
}

func (s *SessionStore) Get(token string) (int64, bool) {
	return s.store.ValidateAuthToken(token)
}

func (s *SessionStore) Delete(token string) {
	if err := s.store.DeleteAuthToken(token); err != nil {
		log.Printf("auth token delete error: %v", err)
	}
}

func SetSessionCookie(w http.ResponseWriter, token string) {
	http.SetCookie(w, &http.Cookie{
		Name:     SessionCookieName,
		Value:    token,
		Path:     "/",
		HttpOnly: true,
		Secure:   true,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   int(SessionDuration.Seconds()),
	})
}

func ClearSessionCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:   SessionCookieName,
		Value:  "",
		Path:   "/",
		MaxAge: -1,
	})
}

func GetSessionToken(r *http.Request) string {
	if h := strings.TrimSpace(r.Header.Get("Authorization")); len(h) > 7 && strings.EqualFold(h[:7], "Bearer ") {
		return strings.TrimSpace(h[7:])
	}
	cookie, err := r.Cookie(SessionCookieName)
	if err != nil {
		return ""
	}
	return cookie.Value
}

// GenerateToken returns a random 32-byte hex token (used for magic links and
// invitations).
func GenerateToken() string {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b)
}
