package main

import (
	"crypto/sha256"
	"errors"
	"net"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const tokenPath = "/run/secrets/api-token"

var bearerToken = regexp.MustCompile(`^[A-Za-z0-9._~+/-]+=*$`)

type config struct {
	env, address, origin      string
	debug                     bool
	readTimeout, writeTimeout time.Duration
	public                    map[string]string
	tokenHash                 [sha256.Size]byte
	source                    string
}

func loadConfig(file string) (config, error) {
	var c config
	// Only these public demo values can appear in the HTTP response.
	c.public = make(map[string]string)
	for _, key := range []string{
		"APP_ENV", "LOG_LEVEL", "HTTP_HOST", "HTTP_PORT", "HTTP_READ_TIMEOUT",
		"HTTP_WRITE_TIMEOUT", "HTTP_MAX_BODY_BYTES", "CORS_ALLOWED_ORIGIN",
		"SQLITE_PATH", "SQLITE_BUSY_TIMEOUT_MS", "SQLITE_JOURNAL_MODE",
	} {
		if value, ok := os.LookupEnv(key); ok {
			c.public[key] = value
		}
	}
	c.env = c.public["APP_ENV"]
	switch c.env {
	case "development", "staging", "production":
	default:
		return c, errors.New("invalid APP_ENV")
	}
	switch c.public["LOG_LEVEL"] {
	case "debug":
		c.debug = true
	case "info":
	default:
		return c, errors.New("invalid LOG_LEVEL")
	}
	host := c.public["HTTP_HOST"]
	port, err := strconv.ParseUint(c.public["HTTP_PORT"], 10, 16)
	if net.ParseIP(host) == nil || err != nil || port == 0 {
		return c, errors.New("invalid HTTP address")
	}
	c.address = net.JoinHostPort(host, strconv.Itoa(int(port)))
	c.readTimeout, err = time.ParseDuration(c.public["HTTP_READ_TIMEOUT"])
	if err != nil || c.readTimeout <= 0 {
		return c, errors.New("invalid HTTP_READ_TIMEOUT")
	}
	c.writeTimeout, err = time.ParseDuration(c.public["HTTP_WRITE_TIMEOUT"])
	if err != nil || c.writeTimeout <= 0 {
		return c, errors.New("invalid HTTP_WRITE_TIMEOUT")
	}
	c.origin = c.public["CORS_ALLOWED_ORIGIN"]
	u, err := url.Parse(c.origin)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Hostname() == "" || c.origin != u.Scheme+"://"+u.Host {
		return c, errors.New("invalid CORS_ALLOWED_ORIGIN")
	}
	if strings.Contains(u.Host, ":") && !strings.HasSuffix(u.Host, "]") {
		if p, e := strconv.ParseUint(u.Port(), 10, 16); e != nil || p == 0 {
			return c, errors.New("invalid CORS_ALLOWED_ORIGIN")
		}
	}

	token, set := os.LookupEnv("API_TOKEN")
	data, err := os.ReadFile(file)
	switch {
	case err == nil:
		if set {
			return c, errors.New("conflicting API_TOKEN sources")
		}
		token = strings.TrimSuffix(strings.TrimSuffix(string(data), "\n"), "\r")
		c.source = tokenPath
	case !errors.Is(err, os.ErrNotExist):
		return c, errors.New("cannot read API_TOKEN")
	default:
		c.source = "environment"
	}
	if token == "" {
		return c, errors.New("API_TOKEN is missing")
	}
	if !bearerToken.MatchString(token) {
		return c, errors.New("invalid API_TOKEN")
	}
	c.public["API_TOKEN_SOURCE"] = c.source
	c.tokenHash = sha256.Sum256([]byte(token))
	return c, nil
}
