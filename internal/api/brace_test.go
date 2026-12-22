package api

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"skinapi/internal/config"
	"skinapi/internal/provider"
)

func TestApplyBraceBlocks(t *testing.T) {
	for _, tc := range []struct {
		name, query, player string
		want                map[string]string // effective params after expansion
	}{
		{
			name:   "match expands pairs",
			query:  "@Notch{type=bust,view=front,size=120}",
			player: "notch", // case-insensitive
			want:   map[string]string{"type": "bust", "view": "front", "size": "120"},
		},
		{
			name:   "mismatch is ignored",
			query:  "@Notch{type=bust,view=front}",
			player: "jeb_",
			want:   map[string]string{},
		},
		{
			name:   "unicode name matches",
			query:  "@Jörg{size=120}",
			player: "jörg",
			want:   map[string]string{"size": "120"},
		},
		{
			name:   "unicode mismatch ignored",
			query:  "@Jörg{size=120}",
			player: "notch",
			want:   map[string]string{},
		},
		{
			name:   "multi-block: matching one wins",
			query:  "@Notch{scale=2}@jeb_{type=drops,size=82}",
			player: "Jeb_", // case-insensitive
			want:   map[string]string{"type": "drops", "size": "82"},
		},
		{
			// Both blocks cut to the same key "@Notch{type"; the second carrier's pairs must
			// not be dropped, and a repeated pair is overridden by the later block.
			name:   "repeated cut key: later block wins",
			query:  "@Notch{type=bust}&@Notch{type=drops,view=front}",
			player: "notch",
			want:   map[string]string{"type": "drops", "view": "front"},
		},
		{
			name:   "old dot syntax coexists with braces",
			query:  "@Notch.scale=2&@Notch{view=front}",
			player: "notch",
			want:   map[string]string{"scale": "2", "view": "front"},
		},
		{
			name:   "36-rune name matches",
			query:  "@aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa{size=64}", // 36 'a' runes
			player: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
			want:   map[string]string{"size": "64"},
		},
		{
			name:   "37-rune name ignored (limit is 36 runes)",
			query:  "@aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa{size=64}", // 37 'a' runes
			player: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
			want:   map[string]string{},
		},
		{
			name:   "multi-byte runes within the 36-rune limit",
			query:  "@Jöörg{size=64}", // 5 runes, 7 bytes
			player: "jöörg",
			want:   map[string]string{"size": "64"},
		},
		{
			name:   "name over 64 bytes still matches (33 Cyrillic runes = 66 bytes)",
			query:  "@ааааааааааааааааааааааааааааааааа{size=64}",
			player: "ааааааааааааааааааааааааааааааааа",
			want:   map[string]string{"size": "64"},
		},
		{
			name:   "empty value skipped",
			query:  "@Notch{type=}",
			player: "notch",
			want:   map[string]string{},
		},
		{
			name:   "empty block skipped",
			query:  "@Notch{}",
			player: "notch",
			want:   map[string]string{},
		},
		{
			name:   "mixed empty and valid",
			query:  "@Notch{type=bust,size=}",
			player: "notch",
			want:   map[string]string{"type": "bust"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := &Server{}
			r := httptest.NewRequest(http.MethodGet, "/avatar/x?"+tc.query, nil)
			s.applyPlayerParams(r, tc.player)
			q := r.URL.Query()
			for k, v := range tc.want {
				if got := q.Get(k); got != v {
					t.Fatalf("%s: got %s=%q, want %q", tc.name, k, got, v)
				}
			}
			if n := len(q); n != len(tc.want) {
				t.Fatalf("%s: query has %d params, want %d: %v", tc.name, n, len(tc.want), q)
			}
			if len(r.URL.RawQuery) > 0 && strings.ContainsAny(r.URL.RawQuery, "@{") {
				t.Fatalf("%s: braces survive in RawQuery: %q", tc.name, r.URL.RawQuery)
			}
		})
	}
}

// A brace-block type override must land on the same canonical render-cache key as a plain
// request for that type: the rewritten path, not the raw query, feeds the key.
func TestBraceBlockTypeReusesCanonicalCacheKey(t *testing.T) {
	prov := steveProv{name: "brace-steve"} // unique name: Register panics on duplicates within the test binary
	provider.Register(prov)
	h := handlerCfg(t, config.Config{Providers: []string{prov.Name()}, RateLimitPerMinute: 100, RenderConcurrency: 1, RenderMaxQueue: 4})

	plain := get(h, "/body/notch")
	if plain.Code != http.StatusOK {
		t.Fatalf("/body/notch: %d", plain.Code)
	}
	braced := get(h, "/avatar/notch?@Notch{type=body}")
	if braced.Code != http.StatusOK {
		t.Fatalf("/avatar/notch?@Notch{type=body}: %d", braced.Code)
	}
	if got, want := braced.Header().Get("ETag"), plain.Header().Get("ETag"); got != want {
		t.Fatalf("brace type override ETag %q != plain /body ETag %q", got, want)
	}
}
