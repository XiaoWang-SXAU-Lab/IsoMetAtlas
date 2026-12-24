package api

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"isometatlas/backend/internal/jobs"
)

func newAuthTestServer(t *testing.T, token, webDir string) *httptest.Server {
	t.Helper()
	manager, err := jobs.NewManager(jobs.Config{
		DataDir:   t.TempDir(),
		EngineBin: "imat-engine",
		DockerBin: "docker",
	})
	if err != nil {
		t.Fatal(err)
	}
	ts := httptest.NewServer(New(manager, webDir, Options{APIToken: token}))
	t.Cleanup(ts.Close)
	return ts
}

func authRequest(t *testing.T, client *http.Client, method, url string, body any, headers map[string]string) (int, []byte, http.Header) {
	t.Helper()
	var reader io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		reader = bytes.NewReader(data)
	}
	req, err := http.NewRequest(method, url, reader)
	if err != nil {
		t.Fatal(err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	for key, value := range headers {
		req.Header.Set(key, value)
	}
	if client == nil {
		client = http.DefaultClient
	}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	return resp.StatusCode, data, resp.Header
}

func TestAuthDisabledByDefault(t *testing.T) {
	ts := newAuthTestServer(t, "", "")
	status, body, _ := authRequest(t, nil, "GET", ts.URL+"/api/auth/status", nil, nil)
	if status != 200 || !strings.Contains(string(body), `"auth_required":false`) || !strings.Contains(string(body), `"authenticated":true`) {
		t.Fatalf("unexpected status without token: %d %s", status, body)
	}
	if status, _, _ := authRequest(t, nil, "GET", ts.URL+"/api/projects", nil, nil); status != 200 {
		t.Fatalf("API should be open when no token configured, got %d", status)
	}
	status, body, _ = authRequest(t, nil, "POST", ts.URL+"/api/auth/login", map[string]any{"token": "anything"}, nil)
	if status != 200 || !strings.Contains(string(body), `"auth_required":false`) || !strings.Contains(string(body), `"authenticated":true`) {
		t.Fatalf("login should no-op when auth disabled: %d %s", status, body)
	}
	if status, _, _ := authRequest(t, nil, "POST", ts.URL+"/api/auth/logout", nil, nil); status != 200 {
		t.Fatalf("logout should succeed when auth disabled, got %d", status)
	}
}

func TestAuthTokenProtectionAndSession(t *testing.T) {
	webDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(webDir, "index.html"), []byte("<html><body>isometatlas shell</body></html>"), 0o644); err != nil {
		t.Fatal(err)
	}
	ts := newAuthTestServer(t, "correct-horse-battery", webDir)

	// Health and static shell stay public; business endpoints require auth.
	if status, _, _ := authRequest(t, nil, "GET", ts.URL+"/api/health", nil, nil); status != 200 {
		t.Fatalf("health should be public, got %d", status)
	}
	if status, body, _ := authRequest(t, nil, "GET", ts.URL+"/", nil, nil); status != 200 || !strings.Contains(string(body), "isometatlas shell") {
		t.Fatalf("static shell should stay public: %d %s", status, body)
	}
	status, body, header := authRequest(t, nil, "GET", ts.URL+"/api/projects", nil, nil)
	if status != 401 || !strings.Contains(header.Get("WWW-Authenticate"), "Bearer") || !strings.Contains(string(body), "authentication required") {
		t.Fatalf("projects should require auth: %d %v %s", status, header, body)
	}
	status, body, _ = authRequest(t, nil, "GET", ts.URL+"/api/auth/status", nil, nil)
	if status != 200 || !strings.Contains(string(body), `"auth_required":true`) || !strings.Contains(string(body), `"authenticated":false`) {
		t.Fatalf("unexpected status with auth: %d %s", status, body)
	}
	// Invalid session cookie and wrong bearer token are rejected.
	if status, _, _ := authRequest(t, nil, "GET", ts.URL+"/api/projects", nil, map[string]string{"Cookie": authSessionCookie + "=bogus"}); status != 401 {
		t.Fatalf("bogus session cookie should be 401, got %d", status)
	}
	if status, _, _ := authRequest(t, nil, "GET", ts.URL+"/api/projects", nil, map[string]string{"Authorization": "Bearer wrong"}); status != 401 {
		t.Fatalf("wrong bearer should be 401, got %d", status)
	}

	// Login validation.
	if status, _, _ := authRequest(t, nil, "POST", ts.URL+"/api/auth/login", map[string]any{"token": "wrong"}, nil); status != 401 {
		t.Fatalf("wrong login token should be 401, got %d", status)
	}
	if status, _, _ := authRequest(t, nil, "POST", ts.URL+"/api/auth/login", map[string]any{"token": ""}, nil); status != 401 {
		t.Fatalf("empty login token should be 401, got %d", status)
	}
	if status, _, _ := authRequest(t, nil, "POST", ts.URL+"/api/auth/login", nil, nil); status != 400 {
		t.Fatalf("missing login body should be 400, got %d", status)
	}
	if status, body, header := authRequest(t, nil, "GET", ts.URL+"/api/projects", nil, map[string]string{"Authorization": "Bearer correct-horse-battery"}); status != 200 {
		t.Fatalf("valid bearer should be 200: %d %s %v", status, body, header)
	}

	// Cookie session login.
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	client := &http.Client{Jar: jar}
	status, body, header = authRequest(t, client, "POST", ts.URL+"/api/auth/login", map[string]any{"token": "correct-horse-battery"}, nil)
	if status != 200 || !strings.Contains(string(body), `"authenticated":true`) {
		t.Fatalf("valid login failed: %d %s", status, body)
	}
	setCookie := header.Get("Set-Cookie")
	for _, want := range []string{authSessionCookie + "=", "HttpOnly", "SameSite=Strict", "Path=/"} {
		if !strings.Contains(setCookie, want) {
			t.Errorf("Set-Cookie missing %q: %s", want, setCookie)
		}
	}
	status, body, _ = authRequest(t, client, "GET", ts.URL+"/api/auth/status", nil, nil)
	if status != 200 || !strings.Contains(string(body), `"authenticated":true`) {
		t.Fatalf("cookie session should authenticate status: %d %s", status, body)
	}
	if status, body, _ := authRequest(t, client, "GET", ts.URL+"/api/projects", nil, nil); status != 200 {
		t.Fatalf("cookie session should access projects: %d %s", status, body)
	}
	status, body, _ = authRequest(t, client, "POST", ts.URL+"/api/projects", map[string]any{"name": "Protected project"}, nil)
	if status != 201 || !strings.Contains(string(body), "Protected project") {
		t.Fatalf("cookie session should create project: %d %s", status, body)
	}

	// Logout invalidates the server-side session and clears the cookie.
	if status, _, _ := authRequest(t, client, "POST", ts.URL+"/api/auth/logout", nil, nil); status != 200 {
		t.Fatalf("logout failed: %d", status)
	}
	if status, _, _ := authRequest(t, client, "GET", ts.URL+"/api/projects", nil, nil); status != 401 {
		t.Fatalf("projects should be 401 after logout, got %d", status)
	}
	// Reusing the old session cookie value directly must also fail.
	sessionValue := ""
	for _, part := range strings.Split(setCookie, ";") {
		if strings.HasPrefix(strings.TrimSpace(part), authSessionCookie+"=") {
			sessionValue = strings.TrimPrefix(strings.TrimSpace(part), authSessionCookie+"=")
		}
	}
	if sessionValue == "" {
		t.Fatal("could not parse session cookie value")
	}
	if status, _, _ := authRequest(t, nil, "GET", ts.URL+"/api/projects", nil, map[string]string{"Cookie": authSessionCookie + "=" + sessionValue}); status != 401 {
		t.Fatalf("deleted session cookie should be 401, got %d", status)
	}
}

func TestAuthCORSPreflightAllowsAuthorizationWithCredentials(t *testing.T) {
	ts := newAuthTestServer(t, "secret", "")
	status, _, header := authRequest(t, nil, "OPTIONS", ts.URL+"/api/projects", nil, map[string]string{
		"Origin":                         "http://localhost:5173",
		"Access-Control-Request-Method":  "GET",
		"Access-Control-Request-Headers": "authorization",
	})
	if status != http.StatusNoContent {
		t.Fatalf("preflight should be 204, got %d", status)
	}
	if header.Get("Access-Control-Allow-Origin") != "http://localhost:5173" {
		t.Fatalf("missing allow origin: %v", header)
	}
	if header.Get("Access-Control-Allow-Credentials") != "true" {
		t.Fatalf("missing allow credentials: %v", header)
	}
	if !strings.Contains(header.Get("Access-Control-Allow-Headers"), "Authorization") {
		t.Fatalf("allow headers missing Authorization: %v", header)
	}
}
