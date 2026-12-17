// Package tlauncher is the TLauncher skin provider.
package tlauncher

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"
	"syscall"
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
		tex:         httpx.NewWithHTTP("TLauncher textures", safeTextureClient(15*time.Second)),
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
	skinURL, err := safeTextureURL(r.Skin.URL)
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
	capeURL, err := safeTextureURL(r.Cape.URL)
	if err != nil {
		return nil, skin.ErrNotFound
	}
	return t.tex.Cape(ctx, capeURL)
}

func safeTextureURL(raw string) (string, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil {
		return "", skin.ErrNotFound
	}
	host := strings.ToLower(u.Hostname())
	if host == "localhost" || strings.HasSuffix(host, ".localhost") || strings.HasSuffix(host, ".local") || strings.HasSuffix(host, ".internal") {
		return "", skin.ErrNotFound
	}
	if ip := net.ParseIP(host); ip != nil {
		if ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalMulticast() || ip.IsLinkLocalUnicast() || ip.IsUnspecified() {
			return "", skin.ErrNotFound
		}
	}
	u.Scheme = "https"
	// Literal-IP checks above do not cover a public hostname resolving to a private IP (DNS rebinding);
	// safeTextureClient also blocks private/reserved resolved IPs at dial time.
	return u.String(), nil
}

func safeTextureClient(timeout time.Duration) *http.Client {
	dialer := &net.Dialer{
		Timeout:   10 * time.Second,
		KeepAlive: 30 * time.Second,
		Control: func(network, address string, _ syscall.RawConn) error {
			host, _, err := net.SplitHostPort(address)
			if err != nil {
				return err
			}
			ip := net.ParseIP(host)
			if ip == nil {
				return nil
			}
			if ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalMulticast() || ip.IsLinkLocalUnicast() || ip.IsUnspecified() {
				return fmt.Errorf("blocked private address")
			}
			return nil
		},
	}
	t := http.DefaultTransport.(*http.Transport).Clone()
	t.DialContext = dialer.DialContext
	return &http.Client{
		Timeout:   timeout,
		Transport: t,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 3 {
				return fmt.Errorf("too many redirects")
			}
			if _, err := safeTextureURL(req.URL.String()); err != nil {
				return fmt.Errorf("blocked redirect target")
			}
			return nil
		},
	}
}
