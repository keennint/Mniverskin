// Package drasl is the Drasl skin provider.
package drasl

import (
	"context"
	"os"
	"strings"

	"skinapi/internal/provider"
	"skinapi/internal/provider/yggdrasil"
	"skinapi/internal/skin"
)

func init() {
	provider.Register(&Drasl{c: yggdrasil.New("Drasl", draslRoot())})
}

type Drasl struct{ c *yggdrasil.Client }

func (*Drasl) Name() string { return "drasl" }
func (*Drasl) ID() int      { return 5 }

func (p *Drasl) FetchUUID(ctx context.Context, id string) (*skin.Skin, error) {
	return p.c.FetchUUID(ctx, id)
}

func (p *Drasl) FetchCape(ctx context.Context, player string) ([]byte, error) {
	return p.c.FetchCape(ctx, player)
}

func (p *Drasl) Fetch(ctx context.Context, player string) (*skin.Skin, error) {
	return p.c.Fetch(ctx, player)
}

// defaultURL is the public Unmojang Drasl instance, used when DRASL_URL is unset.
const defaultURL = "https://drasl.unmojang.org"

// draslRoot builds the API root from DRASL_URL (the base URL of a Drasl instance,
// e.g. https://drasl.example.com). Unset uses the public Unmojang instance; set it
// to "off" to disable the provider.
func draslRoot() string {
	u := strings.TrimRight(strings.TrimSpace(os.Getenv("DRASL_URL")), "/")
	switch u {
	case "":
		u = defaultURL
	case "off":
		return ""
	}
	return u + "/authlib-injector"
}
