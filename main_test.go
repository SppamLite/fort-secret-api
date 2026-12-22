package main

import (
	"bytes"
	"encoding/json"
	"log"
	"maps"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func setup(t *testing.T) string {
	t.Helper()
	data, err := os.ReadFile(".env.example")
	if err != nil {
		t.Fatal(err)
	}
	for line := range strings.Lines(string(data)) {
		if k, v, ok := strings.Cut(strings.TrimSpace(line), "="); ok && !strings.HasPrefix(k, "#") {
			t.Setenv(k, v)
		}
	}
	return filepath.Join(t.TempDir(), "api-token")
}

func TestConfig(t *testing.T) {
	file := setup(t)
	for key, value := range map[string]string{
		"APP_ENV": "secret-label", "LOG_LEVEL": "trace", "HTTP_HOST": "bad", "HTTP_PORT": "65536",
		"HTTP_READ_TIMEOUT": "0s", "HTTP_WRITE_TIMEOUT": "x", "CORS_ALLOWED_ORIGIN": "https://host/path", "API_TOKEN": "two tokens",
	} {
		t.Run(key, func(t *testing.T) {
			t.Setenv(key, value)
			_, err := loadConfig(file)
			if err == nil || (len(value) > 3 && strings.Contains(err.Error(), value)) {
				t.Fatal("expected safe validation error")
			}
		})
	}
	if _, err := loadConfig(filepath.Dir(file)); err == nil || err.Error() != "cannot read API_TOKEN" {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte("mounted-test"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := loadConfig(file); err == nil {
		t.Fatal("accepted both sources")
	}
	os.Unsetenv("API_TOKEN")
	for _, bad := range []string{"", "one\ntwo", " token"} {
		if err := os.WriteFile(file, []byte(bad), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := loadConfig(file); err == nil {
			t.Fatal("invalid file accepted")
		}
	}
	if _, err := loadConfig(file + ".missing"); err == nil || err.Error() != "API_TOKEN is missing" {
		t.Fatal(err)
	}
}

func TestAPI(t *testing.T) {
	for _, source := range []string{"environment", tokenPath} {
		t.Run(source, func(t *testing.T) {
			file := setup(t)
			t.Setenv("UNRELATED", "other-private-data")
			t.Setenv("API_TOKEN_SOURCE", "spoofed")
			const secret = "not-a-real-token"
			if source == tokenPath {
				os.Unsetenv("API_TOKEN")
				if err := os.WriteFile(file, []byte(secret+"\r\n"), 0600); err != nil {
					t.Fatal(err)
				}
			} else {
				t.Setenv("API_TOKEN", secret)
			}
			c, err := loadConfig(file)
			if err != nil {
				t.Fatal(err)
			}
			t.Setenv("APP_ENV", "staging")
			var buf bytes.Buffer
			l := log.New(&buf, "", 0)
			logStartup(l, c)
			handler := newHandler(c, l)
			const path = "/api/env-variables"
			const token = "Bearer " + secret
			request := func(method, url string, status int, auth ...string) *httptest.ResponseRecorder {
				t.Helper()
				r := httptest.NewRequest(method, url, nil)
				r.Header.Set("Origin", c.origin)
				for _, a := range auth {
					r.Header.Add("Authorization", a)
				}
				w := httptest.NewRecorder()
				handler.ServeHTTP(w, r)
				if w.Code != status {
					t.Fatalf("%s %s: got %d, want %d", method, url, w.Code, status)
				}
				return w
			}
			if w := request("GET", "/healthz", 200); strings.TrimSpace(w.Body.String()) != `{"status":"ok"}` {
				t.Fatal("unexpected health response")
			}
			request("GET", "/api/message", 404, token)
			request("GET", "/api/messages", 404, token)
			request("POST", path, 405, token)
			request("GET", path, 401)
			request("GET", path, 401, "Bearer wrong-private")
			request("GET", path, 401, token, token)
			pre := request("OPTIONS", path, 204)
			if pre.Header().Get("Access-Control-Allow-Origin") != c.origin || pre.Header().Get("Access-Control-Allow-Methods") != "GET" {
				t.Fatal("preflight")
			}
			w := request("GET", path, 200, token)
			if w.Header().Get("Cache-Control") != "no-store" || w.Header().Get("Content-Type") != "application/json" {
				t.Fatal("unexpected headers")
			}
			var got map[string]string
			want := map[string]string{
				"APP_ENV": "development", "LOG_LEVEL": "debug", "HTTP_HOST": "127.0.0.1", "HTTP_PORT": "8080",
				"HTTP_READ_TIMEOUT": "5s", "HTTP_WRITE_TIMEOUT": "10s", "HTTP_MAX_BODY_BYTES": "65536",
				"CORS_ALLOWED_ORIGIN": "http://localhost:5173", "SQLITE_PATH": "./data/messages.db",
				"SQLITE_BUSY_TIMEOUT_MS": "5000", "SQLITE_JOURNAL_MODE": "WAL", "API_TOKEN_SOURCE": source,
			}
			if json.Unmarshal(w.Body.Bytes(), &got) != nil || !maps.Equal(got, want) {
				t.Fatal("unexpected public values")
			}
			for _, private := range []string{"other-private-data", secret, "wrong-private", "Authorization"} {
				if strings.Contains(buf.String(), private) {
					t.Fatal("log leak")
				}
			}
		})
	}
}
