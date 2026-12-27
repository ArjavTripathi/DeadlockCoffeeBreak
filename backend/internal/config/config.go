// Package config reads settings from environment variables.
package config

import (
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"strings"
	"time"
)

type Config struct {
	Addr        string
	DatabaseURL string
	// BaseURL is the public address of this server. Discord redirects to it.
	BaseURL string
	// FrontendURL is where users land after login, and the one other origin
	// allowed to call the API.
	FrontendURL string
	// StaticDir holds the built website. Empty means another server hosts it.
	StaticDir           string
	DiscordClientID     string
	DiscordClientSecret string
	AdminDiscordIDs     map[string]bool
	// DevLogin allows login without Discord. It only works on localhost.
	DevLogin       bool
	DeadlockAPIURL string
	DeadlockAPIKey string
	PollInterval   time.Duration
}

func Load() (Config, error) {
	c := Config{
		Addr:                env("ADDR", ":8080"),
		DatabaseURL:         os.Getenv("DATABASE_URL"),
		BaseURL:             strings.TrimRight(env("BASE_URL", "http://localhost:8080"), "/"),
		StaticDir:           os.Getenv("STATIC_DIR"),
		DiscordClientID:     os.Getenv("DISCORD_CLIENT_ID"),
		DiscordClientSecret: os.Getenv("DISCORD_CLIENT_SECRET"),
		AdminDiscordIDs:     map[string]bool{},
		DevLogin:            os.Getenv("DEV_LOGIN") == "true",
		DeadlockAPIURL:      strings.TrimRight(env("DEADLOCK_API_URL", "https://api.deadlock-api.com"), "/"),
		DeadlockAPIKey:      os.Getenv("DEADLOCK_API_KEY"),
	}
	c.FrontendURL = strings.TrimRight(env("FRONTEND_URL", c.BaseURL), "/")
	for id := range strings.SplitSeq(os.Getenv("ADMIN_DISCORD_IDS"), ",") {
		if id = strings.TrimSpace(id); id != "" {
			c.AdminDiscordIDs[id] = true
		}
	}

	if c.DatabaseURL == "" {
		return c, errors.New("DATABASE_URL is required")
	}
	var err error
	if c.PollInterval, err = time.ParseDuration(env("POLL_INTERVAL", "1m")); err != nil || c.PollInterval <= 0 {
		return c, errors.New("POLL_INTERVAL must be a positive duration such as 1m")
	}
	base, err := url.Parse(c.BaseURL)
	if err != nil || base.Host == "" {
		return c, fmt.Errorf("BASE_URL %q is not a URL", c.BaseURL)
	}
	if c.DevLogin && !isLocal(base.Hostname()) {
		return c, errors.New("DEV_LOGIN lets anyone log in as anyone, so it needs a localhost BASE_URL")
	}
	if !c.DevLogin && (c.DiscordClientID == "" || c.DiscordClientSecret == "") {
		return c, errors.New("set DISCORD_CLIENT_ID and DISCORD_CLIENT_SECRET, or DEV_LOGIN=true for local work")
	}
	return c, nil
}

func isLocal(host string) bool {
	ip := net.ParseIP(host)
	return host == "localhost" || (ip != nil && ip.IsLoopback())
}

func env(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
