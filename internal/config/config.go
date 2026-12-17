// Package config reads settings from environment variables.
package config

import (
	"os"
	"runtime"
	"slices"
	"strconv"
	"strings"
)

type Config struct {
	Addr               string
	Providers          []string // default provider order
	RateLimitPerMinute int      // 0 disables
	RenderConcurrency  int
	RenderMaxQueue     int
	TrustProxy         bool   // use the rightmost X-Forwarded-For entry as the client IP
	CacheDir           string // persistent cache directory; empty disables the disk cache
	CacheMaxMB         int
	ProviderStaggerMS  int // head start a provider gets before the next is asked too
	MissTTLSeconds     int // how long an unknown player is remembered (MISS_TTL_SECONDS, default 120)
	LogJSON            bool
	DisableSite        bool // DISABLE_SITE=true serves only the API: no docs page, no /trace or /timings
}

func Load() Config {
	conc := max(1, envInt("RENDER_MAX_CONCURRENCY", runtime.NumCPU()))
	c := Config{
		Addr:               ":" + env("PORT", "8080"),
		Providers:          split(env("PROVIDERS", "mojang,elyby,skmedix,tlauncher,drasl,blessingskin,littleskin")),
		RateLimitPerMinute: envInt("RATE_LIMIT_PER_MINUTE", 120),
		RenderConcurrency:  conc,
		RenderMaxQueue:     max(1, envInt("RENDER_MAX_QUEUE", conc*16)),
		TrustProxy:         env("TRUST_PROXY", "true") != "false",
		CacheDir:           env("CACHE_DIR", "cache"),
		CacheMaxMB:         envInt("CACHE_MAX_MB", 512),
		ProviderStaggerMS:  envInt("PROVIDER_STAGGER_MS", 300),
		MissTTLSeconds:     envInt("MISS_TTL_SECONDS", 120),
		LogJSON:            env("LOG_FORMAT", "text") == "json",
		DisableSite:        isTrue(env("DISABLE_SITE", "false")),
	}
	// Servers from EXTRA_BLESSING_SITES register as extra1/extra2; use them as the last fallbacks.
	extras := 0
	for _, s := range strings.Split(os.Getenv("EXTRA_BLESSING_SITES"), ",") {
		if strings.TrimSpace(s) != "" {
			extras++
		}
	}
	for i := 1; i <= min(extras, 2); i++ {
		name := "extra" + strconv.Itoa(i)
		if !slices.Contains(c.Providers, name) {
			c.Providers = append(c.Providers, name)
		}
	}
	return c
}

func isTrue(v string) bool {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "1", "true", "yes", "on":
		return true
	}
	return false
}

func split(s string) []string {
	var out []string
	for _, p := range strings.Split(s, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

func env(k, d string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return d
}

func envInt(k string, d int) int {
	if v, err := strconv.Atoi(os.Getenv(k)); err == nil {
		return v
	}
	return d
}
