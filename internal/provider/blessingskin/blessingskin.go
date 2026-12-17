// Package blessingskin is the Blessing Skin skin provider.
package blessingskin

import (
	"context"

	"skinapi/internal/provider"
	"skinapi/internal/provider/blessing"
	"skinapi/internal/skin"
)

func init() {
	provider.Register(&BlessingSkin{c: blessing.New("Blessing Skin", "https://skin.prinzeugen.net")})
}

type BlessingSkin struct{ c *blessing.Site }

func (*BlessingSkin) Name() string { return "blessingskin" }
func (*BlessingSkin) ID() int      { return 6 }

func (p *BlessingSkin) FetchUUID(ctx context.Context, id string) (*skin.Skin, error) {
	return p.c.FetchUUID(ctx, id)
}

func (p *BlessingSkin) FetchTextureID(ctx context.Context, tid string) (*skin.Skin, error) {
	return p.c.FetchTextureID(ctx, tid)
}

func (p *BlessingSkin) FetchCape(ctx context.Context, player string) ([]byte, error) {
	return p.c.FetchCape(ctx, player)
}

func (p *BlessingSkin) Fetch(ctx context.Context, player string) (*skin.Skin, error) {
	return p.c.Fetch(ctx, player)
}
