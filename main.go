package main

import (
	"crypto/sha256"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"strings"
)

func authorized(r *http.Request, expected [sha256.Size]byte) bool {
	auth := r.Header.Values("Authorization")
	if len(auth) != 1 {
		return false
	}
	scheme, value, ok := strings.Cut(auth[0], " ")
	if !ok || !strings.EqualFold(scheme, "Bearer") {
		return false
	}
	supplied := sha256.Sum256([]byte(strings.TrimLeft(value, " ")))
	return subtle.ConstantTimeCompare(supplied[:], expected[:]) == 1
}

func newHandler(c config, logger *log.Logger) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
	})
	mux.HandleFunc("GET /api/env-variables", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		if !authorized(r, c.tokenHash) {
			w.Header().Set("WWW-Authenticate", `Bearer realm="secret-api"`)
			http.Error(w, "Unauthorized", http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(c.public)
	})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if c.debug {
			defer func() { logger.Printf("route=%s", r.Pattern) }()
		}
		w.Header().Set("Vary", "Origin")
		if r.Header.Get("Origin") == c.origin {
			w.Header().Set("Access-Control-Allow-Origin", c.origin)
			if r.Method == http.MethodOptions && r.URL.Path == "/api/env-variables" {
				w.Header().Set("Access-Control-Allow-Methods", "GET")
				w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type")
				w.WriteHeader(http.StatusNoContent)
				return
			}
		}
		mux.ServeHTTP(w, r)
	})
}

func logStartup(l *log.Logger, c config) {
	l.Printf("APP_ENV=%s\nAPI_TOKEN=configured source=%s\nlistening on %s", c.env, c.source, c.address)
}

func run(l *log.Logger) error {
	c, err := loadConfig(tokenPath)
	if err != nil {
		return err
	}
	listener, err := net.Listen("tcp", c.address)
	if err != nil {
		return errors.New("cannot listen on HTTP address")
	}
	server := http.Server{
		Handler:      newHandler(c, l),
		ReadTimeout:  c.readTimeout,
		WriteTimeout: c.writeTimeout,
		ErrorLog:     log.New(io.Discard, "", 0),
	}
	logStartup(l, c)
	if server.Serve(listener) != nil {
		return errors.New("HTTP server stopped")
	}
	return nil
}

func main() {
	l := log.New(os.Stderr, "", 0)
	if err := run(l); err != nil {
		l.Fatal(err)
	}
}
