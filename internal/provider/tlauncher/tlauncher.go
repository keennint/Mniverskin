// Package tlauncher is the TLauncher skin provider.
package tlauncher

import (
	"context"
	"encoding/json"
	"net/url"
	"strings"
	"time"

	"skinapi/internal/provider"
	"skinapi/internal/provider/httpx"
	"skinapi/internal/skin"
)

const defaultProfileURL = "https://auth.tlauncher.org/skin/profile/texture/login/"

func init() {
	provider.Register(&TLauncher{
		profileBase: defaultProfileURL,
		api:         httpx.New("TLauncher", 10*time.Second, ""),
		tex:         httpx.NewWithHTTP("TLauncher textures", httpx.SafeTextureClient(15*time.Second)),
	})
}

type TLauncher struct {
	profileBase string
	api, tex    *httpx.Client
}

type profile struct {
	Skin struct {
		URL      string `json:"url"`
		Metadata struct {
			Model string `json:"model"`
		} `json:"metadata"`
	} `json:"SKIN"`
	Cape struct {
		URL string `json:"url"`
	} `json:"CAPE"`
}

func (*TLauncher) Name() string { return "tlauncher" }
func (*TLauncher) ID() int      { return 3 }

func (t *TLauncher) profile(ctx context.Context, player string) (profile, error) {
	var r profile
	if player == "" || player == "." || player == ".." || strings.ContainsAny(player, "/\\") {
		return r, skin.ErrNotFound
	}
	b, err := t.api.GetBytes(ctx, t.profileBase+url.PathEscape(player), 1<<16)
	if err != nil {
		return r, err
	}
	// Unknown names may be answered with a non-JSON page.
	if json.Unmarshal(b, &r) != nil {
		return r, skin.ErrNotFound
	}
	return r, nil
}

func (t *TLauncher) Fetch(ctx context.Context, player string) (*skin.Skin, error) {
	r, err := t.profile(ctx, player)
	if err != nil {
		return nil, err
	}
	skinURL, err := httpx.SafeTextureURL(r.Skin.URL)
	if err != nil {
		return nil, skin.ErrNotFound
	}
	return t.tex.Texture(ctx, skinURL, r.Skin.Metadata.Model == "slim")
}

func (t *TLauncher) FetchCape(ctx context.Context, player string) ([]byte, error) {
	r, err := t.profile(ctx, player)
	if err != nil {
		return nil, err
	}
	if r.Cape.URL == "" {
		return nil, skin.ErrNotFound
	}
	capeURL, err := httpx.SafeTextureURL(r.Cape.URL)
	if err != nil {
		return nil, skin.ErrNotFound
	}
	return t.tex.Cape(ctx, capeURL)
}
