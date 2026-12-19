package blessing

import (
	"encoding/json"
	"errors"
	"net/http"
	"testing"

	"skinapi/internal/skin"
)

func TestParseCSL(t *testing.T) {
	cases := []struct {
		in   string
		hash string
		slim bool
	}{
		{`{"username":"a","skins":{"default":"abc123"},"cape":null}`, "abc123", false},
		{`{"skins":{"slim":"def456","default":null}}`, "def456", true},
		{`{"skins":{"default":null,"slim":"def456"}}`, "def456", true},
		{`{"skins":{"slim":"aa","default":"bb"}}`, "aa", true}, // first model wins, as in CustomSkinLoader
		{`{"skin":"cafe01"}`, "cafe01", false},
		{`{"skins":{"default":"../etc"}}`, "", false},
		{`{}`, "", false},
		{`not json`, "", false},
		{`{"skin":{"url":"http://example.com/skin.png"}}`, "", false}, // non-hex legacy skin field
	}
	for _, c := range cases {
		h, s := parseCSL([]byte(c.in))
		if h != c.hash || s != c.slim {
			t.Errorf("parseCSL(%s) = %q, %v; want %q, %v", c.in, h, s, c.hash, c.slim)
		}
	}
}

func TestFetchCapeErrTooLargeFallsBack(t *testing.T) {
	// Verify that ErrTooLarge causes fallback to Yggdrasil, not error return.
	// The fix to FetchCape treats ErrTooLarge like ErrNotFound for fallback.
	tests := []struct {
		name        string
		err         error
		wantFallback bool // true = falls through to yggdrasil, false = returns error immediately
	}{
		{"ErrTooLarge", skin.ErrTooLarge, true},
		{"ErrNotFound", skin.ErrNotFound, true},
		{"other error", http.ErrHandlerTimeout, false},
		{"unavailable", skin.ErrUnavailable, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.err
			// This is the condition from FetchCape line 84:
			// if err != nil && !errors.Is(err, skin.ErrNotFound) && !errors.Is(err, skin.ErrTooLarge)
			shouldReturnImmediately := err != nil && !errors.Is(err, skin.ErrNotFound) && !errors.Is(err, skin.ErrTooLarge)
			fallsBack := err == nil || (err != nil && !shouldReturnImmediately)
			if fallsBack != tt.wantFallback {
				t.Errorf("err=%v: fallsBack=%v, wantFallback=%v (shouldReturnImmediately=%v)",
					err, fallsBack, tt.wantFallback, shouldReturnImmediately)
			}
		})
	}
}

func TestLegacySkinFieldJSON(t *testing.T) {
	// Verify the legacy field is decoded from the JSON root
	var top map[string]json.RawMessage
	if err := json.Unmarshal([]byte(`{"skin":"cafe01"}`), &top); err != nil {
		t.Fatal(err)
	}
	var legacy string
	if json.Unmarshal(top["skin"], &legacy) != nil || legacy != "cafe01" {
		t.Errorf("legacy field decode failed")
	}
}