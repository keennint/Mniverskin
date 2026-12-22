// Package config reads settings from environment variables.
package config

import (
	"net/url"
	"os"
	"runtime"
	"slices"
	"strconv"
	"strings"
)

type Config struct {
	Addr                    string
	Providers               []string // default provider order
	RateLimitPerMinute      int      // 0 disables
	RenderConcurrency       int
	RenderMaxQueue          int
	TrustProxy              bool   // use the rightmost X-Forwarded-For entry as the client IP
	CacheDir                string // persistent cache directory; empty disables the disk cache
	CacheMaxMB              int
	ProviderStaggerMS       int // head start a provider gets before the next is asked too
	MissTTLSeconds          int // how long an unknown player is remembered (MISS_TTL_SECONDS, default 300)
	LogJSON                 bool
	DisableSite             bool   // DISABLE_SITE=true serves only the API: no docs page, no /trace or /timings
	MetricsToken            string // METRICS_TOKEN: upstream error details on /providers and /trace are visible only with this token
	TraceConcurrency        int    // TRACE_CONCURRENCY: max concurrent trace renders (default 4)
	RenderRetryAfterSeconds int    // RENDER_RETRY_AFTER_SECONDS: Retry-After value when render queue is full (default 2)

	// Flood protection sized for a busy deployment (hundreds to ~1200 concurrent players
	// behind one bot IP): the per-IP limiter cannot catch a distributed flood, and the
	// bot itself is a single high-volume client, so these work per deployment, not per IP.
	GlobalRateLimitPerMinute int // GLOBAL_RATE_LIMIT_PER_MINUTE: requests/min for the whole API (0 = off)
	LookupBudgetPerMinute    int // LOOKUP_BUDGET_PER_MINUTE: uncached provider lookups/min (0 = off)
	LookupMaxConcurrent      int // LOOKUP_MAX_CONCURRENT: parallel provider lookups (0 = off)
}

func Load() Config {
	conc := max(1, envInt("RENDER_MAX_CONCURRENCY", runtime.NumCPU()))
	c := Config{
		Addr:                     ":" + env("PORT", "8080"),
		Providers:                split(env("PROVIDERS", "mojang,elyby,skmedix,tlauncher,drasl,blessingskin,littleskin")),
		RateLimitPerMinute:       max(0, envInt("RATE_LIMIT_PER_MINUTE", 120)),
		RenderConcurrency:        conc,
		RenderMaxQueue:           max(1, envInt("RENDER_MAX_QUEUE", conc*16)),
		TrustProxy:               isTrue(env("TRUST_PROXY", "false")),
		CacheDir:                 env("CACHE_DIR", "cache"),
		CacheMaxMB:               max(0, envInt("CACHE_MAX_MB", 512)), // negative would mean unlimited in diskcache.Open
		ProviderStaggerMS:        max(0, envInt("PROVIDER_STAGGER_MS", 300)),
		MissTTLSeconds:           envInt("MISS_TTL_SECONDS", 300),
		LogJSON:                  env("LOG_FORMAT", "text") == "json",
		DisableSite:              isTrue(env("DISABLE_SITE", "false")),
		MetricsToken:             os.Getenv("METRICS_TOKEN"),
		TraceConcurrency:         max(1, envInt("TRACE_CONCURRENCY", 4)),
		RenderRetryAfterSeconds:  max(1, envInt("RENDER_RETRY_AFTER_SECONDS", 2)),
		GlobalRateLimitPerMinute: max(0, envInt("GLOBAL_RATE_LIMIT_PER_MINUTE", 24000)),
		LookupBudgetPerMinute:    max(0, envInt("LOOKUP_BUDGET_PER_MINUTE", 450)),
		LookupMaxConcurrent:      max(0, envInt("LOOKUP_MAX_CONCURRENT", 64)),
	}
	// Servers from EXTRA_BLESSING_SITES register as extra1/extra2 (provider/extrasites);
	// count only the URLs that actually register there, numbered over the valid ones.
	valid := 0
	for _, s := range strings.Split(os.Getenv("EXTRA_BLESSING_SITES"), ",") {
		if extraSiteOK(s) {
			valid++
		}
	}
	for i := 1; i <= min(valid, 2); i++ {
		name := "extra" + strconv.Itoa(i)
		if !slices.Contains(c.Providers, name) {
			c.Providers = append(c.Providers, name)
		}
	}
	return c
}

// extraSiteOK mirrors blessing.New's validity rule.
func extraSiteOK(raw string) bool {
	u, err := url.Parse(strings.TrimRight(strings.TrimSpace(raw), "/"))
	return err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != ""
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

// EnvInt reads an integer env var, falling back to def when unset or unparsable.
// Exported so packages that build clients at init time (httpx, service breaker)
// can honor admin knobs without an import cycle.
func EnvInt(k string, d int) int { return envInt(k, d) }

func envInt(k string, d int) int {
	if v, err := strconv.Atoi(os.Getenv(k)); err == nil {
		return v
	}
	return d
}
