package provider

import (
	"context"
	"testing"

	"skinapi/internal/skin"
)

type dupProvider struct{}

func (dupProvider) Name() string { return "dup" }
func (dupProvider) ID() int      { return 99 }
func (dupProvider) Fetch(ctx context.Context, player string) (*skin.Skin, error) {
	return nil, skin.ErrNotFound
}

// TestRegisterDuplicate panics when the same name is registered twice.
func TestRegisterDuplicate(t *testing.T) {
	// Reset registry by creating a new package-level test
	// Since registry is package-private, we test the panic directly
	defer func() {
		if r := recover(); r == nil {
			t.Fatal("expected panic on duplicate registration")
		}
	}()

	p := dupProvider{}
	Register(p)
	Register(p) // second registration should panic
}
