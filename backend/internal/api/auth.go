package api

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"net/http"
	"strings"
	"sync"
	"time"
)

const (
	authSessionCookie = "isometatlas_session"
	authSessionTTL    = 30 * 24 * time.Hour
)

// Options configures optional server features. APIToken empty keeps the
// default unauthenticated local/trusted-network behavior.
type Options struct {
	APIToken string
}

type authState struct {
	token     string
	tokenHash [sha256.Size]byte
	sessions  map[string]time.Time
	mu        sync.Mutex
}

func newAuthState(token string) *authState {
	a := &authState{token: token, sessions: map[string]time.Time{}}
	if token != "" {
		a.tokenHash = sha256.Sum256([]byte(token))
	}
	return a
}

func (a *authState) required() bool {
	return a != nil && a.token != ""
}

func (a *authState) tokenMatches(candidate string) bool {
	if !a.required() {
		return true
	}
	sum := sha256.Sum256([]byte(candidate))
	return subtle.ConstantTimeCompare(sum[:], a.tokenHash[:]) == 1
}

func (a *authState) createSession() (string, error) {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	id := hex.EncodeToString(raw)
	now := time.Now()
	a.mu.Lock()
	defer a.mu.Unlock()
	for key, expires := range a.sessions {
		if !expires.After(now) {
			delete(a.sessions, key)
		}
	}
	a.sessions[id] = now.Add(authSessionTTL)
	return id, nil
}

func (a *authState) validSession(id string) bool {
	if id == "" {
		return false
	}
	now := time.Now()
	a.mu.Lock()
	defer a.mu.Unlock()
	expires, ok := a.sessions[id]
	if !ok {
		return false
	}
	if !expires.After(now) {
		delete(a.sessions, id)
		return false
	}
	return true
}

func (a *authState) deleteSession(id string) {
	if id == "" {
		return
	}
	a.mu.Lock()
	delete(a.sessions, id)
	a.mu.Unlock()
}

func (a *authState) validRequest(r *http.Request) bool {
	if !a.required() {
		return true
	}
	header := strings.TrimSpace(r.Header.Get("Authorization"))
	if len(header) > 7 && strings.EqualFold(header[:7], "bearer ") {
		return a.tokenMatches(strings.TrimSpace(header[7:]))
	}
	if cookie, err := r.Cookie(authSessionCookie); err == nil {
		return a.validSession(cookie.Value)
	}
	return false
}

func (a *authState) middleware(next http.Handler) http.Handler {
	if !a.required() {
		return next
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path := r.URL.Path
		if !strings.HasPrefix(path, "/api/") ||
			path == "/api/health" ||
			path == "/api/auth/status" ||
			path == "/api/auth/login" ||
			path == "/api/auth/logout" {
			next.ServeHTTP(w, r)
			return
		}
		if !a.validRequest(r) {
			w.Header().Set("WWW-Authenticate", `Bearer realm="isometatlas"`)
			writeError(w, http.StatusUnauthorized, "authentication required")
			return
		}
		next.ServeHTTP(w, r)
	})
}
