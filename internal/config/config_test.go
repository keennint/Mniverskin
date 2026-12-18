package config

import (
	"slices"
	"testing"
)

func TestNumericsClampToNonNegative(t *testing.T) {
	t.Setenv("CACHE_MAX_MB", "-5")
	t.Setenv("RATE_LIMIT_PER_MINUTE", "-1")
	t.Setenv("PROVIDER_STAGGER_MS", "-100")
	c := Load()
	// A negative budget reaches diskcache.Open as maxBytes <= 0 == unlimited.
	if c.CacheMaxMB != 0 {
		t.Errorf("negative CACHE_MAX_MB must clamp to 0, got %d", c.CacheMaxMB)
	}
	if c.RateLimitPerMinute != 0 {
		t.Errorf("negative RATE_LIMIT_PER_MINUTE must clamp to 0, got %d", c.RateLimitPerMinute)
	}
	if c.ProviderStaggerMS != 0 {
		t.Errorf("negative PROVIDER_STAGGER_MS must clamp to 0, got %d", c.ProviderStaggerMS)
	}

	t.Setenv("CACHE_MAX_MB", "0")
	if c := Load(); c.CacheMaxMB != 0 {
		t.Errorf("CACHE_MAX_MB=0 must stay 0, got %d", c.CacheMaxMB)
	}
}

func TestTrustProxy(t *testing.T) {
	t.Setenv("TRUST_PROXY", "") // env() treats empty as unset
	if Load().TrustProxy {
		t.Error("TRUST_PROXY unset must default to false")
	}
	t.Setenv("TRUST_PROXY", "true")
	if !Load().TrustProxy {
		t.Error("TRUST_PROXY=true must be true")
	}
	t.Setenv("TRUST_PROXY", "false")
	if Load().TrustProxy {
		t.Error("TRUST_PROXY=false must be false")
	}
}

func TestExtraSitesCountOnlyValidURLs(t *testing.T) {
	t.Setenv("EXTRA_BLESSING_SITES", "not-a-url,https://ok.example")
	c := Load()
	if !slices.Contains(c.Providers, "extra1") {
		t.Error("the valid site must be appended as extra1")
	}
	if slices.Contains(c.Providers, "extra2") {
		t.Error("the invalid entry must not create a provider that never registers")
	}

	// Numbering runs over valid entries only.
	t.Setenv("EXTRA_BLESSING_SITES", "https://a.example,ftp://bad.example,https://b.example")
	c = Load()
	if !slices.Contains(c.Providers, "extra1") || !slices.Contains(c.Providers, "extra2") {
		t.Errorf("two valid sites should yield extra1+extra2, got %v", c.Providers)
	}

	t.Setenv("EXTRA_BLESSING_SITES", "nope,also-bad")
	if c := Load(); slices.ContainsFunc(c.Providers, func(p string) bool { return len(p) > 5 && p[:5] == "extra" }) {
		t.Errorf("no valid sites means no extra providers, got %v", c.Providers)
	}
}
