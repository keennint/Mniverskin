package service

import (
	"context"
	"errors"
	"time"

	"skinapi/internal/metrics"
	"skinapi/internal/provider"
	"skinapi/internal/skin"
)

// ---- querying providers ----

// errSkip marks a provider that cannot answer this kind of request; it is neither a miss nor a failure.
var errSkip = errors.New("provider skipped")

// race asks the providers in priority order, but not strictly one after another:
// the next provider is also started after s.stagger, or at once when the previous
// one answered "not found". The first provider in order that has a result wins,
// so the answer is the same as asking them one by one, only faster.
func race[T any](ctx context.Context, s *Service, order []provider.Provider, fan bool, call func(context.Context, provider.Provider) (T, error)) (val T, idx int, unavailable bool) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	n := len(order)
	type res struct {
		val T
		err error
	}
	results := make([]chan res, n)
	began := make([]chan struct{}, n)
	failed := make([]chan struct{}, n)
	for i := range order {
		results[i] = make(chan res, 1)
		began[i] = make(chan struct{})
		failed[i] = make(chan struct{})
	}
	for i, p := range order {
		go func() {
			beganClosed := false
			closeBegan := func() {
				if !beganClosed {
					close(began[i])
					beganClosed = true
				}
			}
			defer closeBegan() // unblocks i+1 even on early exit
			if i > 0 {
				select {
				case <-began[i-1]:
				case <-ctx.Done():
				}
				var timer <-chan time.Time
				if w := s.wait(order[i-1]); w > 0 && !fan {
					t := time.NewTimer(w)
					defer t.Stop()
					timer = t.C
				} else {
					c := make(chan time.Time)
					close(c)
					timer = c
				}
				select {
				case <-timer:
				case <-failed[i-1]:
				case <-ctx.Done():
				}
			}
			if ctx.Err() != nil {
				note(ctx, p.Name(), time.Now(), ctx.Err())
				results[i] <- res{err: ctx.Err()}
				close(failed[i])
				return
			}
			start := time.Now()
			allowed, probe := s.br.allow(p.Name(), start)
			if !allowed {
				var zero T
				note(ctx, p.Name(), start, errBreakerOpen)
				results[i] <- res{val: zero, err: errBreakerOpen}
				close(failed[i])
				return
			}
			closeBegan() // the provider is starting now, so i+1's stagger timer can start
			v, err := call(ctx, p)
			note(ctx, p.Name(), start, err)
			if errors.Is(err, errSkip) || ctx.Err() != nil {
				s.br.release(p.Name(), probe)
			} else {
				s.br.record(p.Name(), probe, err != nil && !errors.Is(err, skin.ErrNotFound), time.Now())
			}
			switch {
			case errors.Is(err, errSkip):
			case err == nil:
				metrics.Observe(p.Name(), metrics.Found, time.Since(start), nil)
			case errors.Is(err, skin.ErrNotFound):
				metrics.Observe(p.Name(), metrics.NotFound, time.Since(start), nil)
			case ctx.Err() == nil:
				metrics.Observe(p.Name(), metrics.Failed, time.Since(start), err)
			}
			results[i] <- res{val: v, err: err}
			if err != nil {
				close(failed[i])
			}
		}()
	}
	for i := range order {
		var r res
		select {
		case r = <-results[i]:
		case <-ctx.Done():
			var zero T
			return zero, -1, true
		}
		if r.err == nil {
			return r.val, i, unavailable
		}
		if !errors.Is(r.err, skin.ErrNotFound) && !errors.Is(r.err, errSkip) {
			unavailable = true
		}
	}
	var zero T
	return zero, -1, unavailable
}

func (s *Service) query(ctx context.Context, player string, order []provider.Provider) (Result, bool) {
	id, isUUID := provider.ParseUUID(player)
	tid, isTID := provider.ParseTextureID(player)
	// A name some provider cannot have (Chinese, accents...) is a long-tail lookup: ask every
	// remaining source at once, so a hit on the last one costs its latency, not the sum of all.
	fan := false
	if !isTID && !isUUID {
		for _, p := range order {
			if nf, ok := p.(provider.NameFilter); ok && !nf.AcceptsName(player) {
				fan = true
			}
		}
	}
	sk, i, unavailable := race(ctx, s, order, fan, func(ctx context.Context, p provider.Provider) (*skin.Skin, error) {
		var sk *skin.Skin
		var err error
		switch {
		case isTID:
			tp, ok := p.(provider.TextureIDProvider)
			if !ok {
				return nil, errSkip
			}
			sk, err = tp.FetchTextureID(ctx, tid)
		case isUUID:
			up, ok := p.(provider.UUIDProvider)
			if !ok {
				return nil, errSkip
			}
			sk, err = up.FetchUUID(ctx, id)
		default:
			if nf, ok := p.(provider.NameFilter); ok && !nf.AcceptsName(player) {
				return nil, errSkip // e.g. Chinese names can never exist on Mojang
			}
			sk, err = p.Fetch(ctx, player)
		}
		if err == nil && sk == nil {
			err = skin.ErrNotFound
		}
		if err != nil {
			return nil, err
		}
		sk.Source = p.Name()
		return sk, nil
	})
	if i >= 0 {
		return Result{Status: Found, Skin: sk}, unavailable
	}
	if unavailable {
		return Result{Status: Unavailable}, true
	}
	return Result{Status: NotFound}, false
}

func (s *Service) queryCape(ctx context.Context, player string, order []provider.Provider) (Result, bool) {
	if _, isTID := provider.ParseTextureID(player); isTID {
		return Result{Status: NotFound}, false
	}
	b, i, unavailable := race(ctx, s, order, false, func(ctx context.Context, p provider.Provider) ([]byte, error) {
		cp, ok := p.(provider.CapeProvider)
		if !ok {
			return nil, errSkip
		}
		b, err := cp.FetchCape(ctx, player)
		if err == nil && len(b) == 0 {
			err = skin.ErrNotFound
		}
		return b, err
	})
	if i >= 0 {
		return Result{Status: Found, Cape: b}, unavailable
	}
	if unavailable {
		return Result{Status: Unavailable}, true
	}
	return Result{Status: NotFound}, false
}
