// Package mojang is the Mojang skin provider (username -> UUID -> session profile -> texture).
package mojang

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/url"
	"strings"
	"time"

	"skinapi/internal/cache"
	"skinapi/internal/provider"
	"skinapi/internal/provider/httpx"
	"skinapi/internal/skin"
)

const (
	idTTL      = 10 * time.Minute
	lookupURL  = "https://api.mojang.com/users/profiles/minecraft/"
	profileURL = "https://sessionserver.mojang.com/session/minecraft/profile/"
)

func init() {
	provider.Register(&Mojang{
		api:  httpx.New("Mojang", 10*time.Second, ""),
		tex:  httpx.NewWithHTTP("Mojang textures", httpx.SafeTextureClient(15*time.Second)),
		ids:  cache.New[string](20000, nil),
		prof: cache.New[profile](20000, nil),
	})
}

type Mojang struct {
	api, tex *httpx.Client
	ids      *cache.Cache[string] // lowercase username -> UUID, saves a round trip when a skin is refetched
	flight   flights
	prof     *cache.Cache[profile] // UUID -> textures; the skin and cape lookups of one player share one session request
}

// profile is the parsed textures property of a session profile.
type profile struct{ skin, cape texture }

const profileTTL = 60 * time.Second // the session server rate-limits per profile, so don't ask twice in a minute

func (*Mojang) Name() string { return "mojang" }
func (*Mojang) ID() int      { return 1 }

// AcceptsName: Java usernames are 1-16 characters of A-Z, a-z, 0-9 and underscore.
func (*Mojang) AcceptsName(player string) bool {
	if len(player) == 0 || len(player) > 16 {
		return false
	}
	for i := 0; i < len(player); i++ {
		c := player[i]
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '_') {
			return false
		}
	}
	return true
}

type texture struct {
	URL      string `json:"url"`
	Metadata struct {
		Model string `json:"model"`
	} `json:"metadata"`
}

func (m *Mojang) lookupID(ctx context.Context, player string) (string, error) {
	key := strings.ToLower(player)
	if id, ok := m.ids.Get(key); ok {
		return id, nil
	}
	v, err := m.flight.do(ctx, "n:"+key, func(ctx context.Context) (any, error) {
		var prof struct {
			ID string `json:"id"`
		}
		b, err := m.api.GetBytes(ctx, lookupURL+url.PathEscape(player), 1<<16)
		if err != nil {
			return nil, err
		}
		if json.Unmarshal(b, &prof) != nil || prof.ID == "" {
			return nil, skin.ErrNotFound
		}
		m.ids.Set(key, prof.ID, idTTL)
		return prof.ID, nil
	})
	if err != nil {
		return "", err
	}
	return v.(string), nil
}

// textures reads the signed textures property of a session profile.
func (m *Mojang) textures(ctx context.Context, id string) (skinTex, capeTex texture, err error) {
	if p, ok := m.prof.Get(id); ok {
		return p.skin, p.cape, nil
	}
	// One request per UUID at a time: a skin and a cape lookup starting together share it.
	v, err := m.flight.do(ctx, "p:"+id, func(ctx context.Context) (any, error) {
		sk, cp, err := m.fetchTextures(ctx, id)
		if err != nil {
			return nil, err
		}
		pr := profile{sk, cp}
		m.prof.Set(id, pr, profileTTL)
		return pr, nil
	})
	if err != nil {
		return skinTex, capeTex, err
	}
	pr := v.(profile)
	return pr.skin, pr.cape, nil
}

func (m *Mojang) fetchTextures(ctx context.Context, id string) (skinTex, capeTex texture, err error) {
	b, err := m.api.GetBytes(ctx, profileURL+url.PathEscape(id), 1<<16)
	if err != nil {
		return skinTex, capeTex, err
	}
	var sess struct {
		Properties []struct{ Name, Value string } `json:"properties"`
	}
	if json.Unmarshal(b, &sess) != nil {
		return skinTex, capeTex, skin.ErrNotFound
	}
	for _, p := range sess.Properties {
		if !strings.EqualFold(p.Name, "textures") {
			continue
		}
		raw, err := base64.StdEncoding.DecodeString(p.Value)
		if err != nil {
			return skinTex, capeTex, skin.ErrNotFound
		}
		var payload struct {
			Textures struct {
				Skin texture `json:"SKIN"`
				Cape texture `json:"CAPE"`
			} `json:"textures"`
		}
		if json.Unmarshal(raw, &payload) != nil {
			return skinTex, capeTex, skin.ErrNotFound
		}
		return payload.Textures.Skin, payload.Textures.Cape, nil
	}
	return skinTex, capeTex, skin.ErrNotFound
}

func (m *Mojang) Fetch(ctx context.Context, player string) (*skin.Skin, error) {
	id, err := m.lookupID(ctx, player)
	if err != nil {
		return nil, err
	}
	return m.FetchUUID(ctx, id)
}

// FetchUUID reads the session profile of a UUID (32 hex digits).
func (m *Mojang) FetchUUID(ctx context.Context, id string) (*skin.Skin, error) {
	t, _, err := m.textures(ctx, id)
	if err != nil {
		return nil, err
	}
	if t.URL == "" {
		return nil, skin.ErrNotFound
	}
	skinURL, err := httpx.SafeTextureURL(t.URL)
	if err != nil {
		return nil, skin.ErrNotFound
	}
	return m.tex.Texture(ctx, skinURL, t.Metadata.Model == "slim")
}

// FetchCape returns the player's Mojang cape (also resolves UUIDs).
func (m *Mojang) FetchCape(ctx context.Context, player string) ([]byte, error) {
	id, ok := provider.ParseUUID(player)
	if !ok {
		var err error
		if id, err = m.lookupID(ctx, player); err != nil {
			return nil, err
		}
	}
	_, c, err := m.textures(ctx, id)
	if err != nil {
		return nil, err
	}
	if c.URL == "" {
		return nil, skin.ErrNotFound
	}
	capeURL, err := httpx.SafeTextureURL(c.URL)
	if err != nil {
		return nil, skin.ErrNotFound
	}
	return m.tex.Cape(ctx, capeURL)
}
