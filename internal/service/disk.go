package service

import (
	"log/slog"
	"strings"
	"time"

	"skinapi/internal/skin"
)

// ---- disk persistence ----

// Disk entries are binary: magic 'C', status, flags (1 = slim), source length, source, raw PNG.
// The magic was bumped from 'B' so pre-fix entries stored under the old colliding "cape:"
// keys are ignored instead of being decoded as a skin for a player named "cape:...".
const diskMagic = 'C'

type diskEntry struct {
	Status Status
	Slim   bool
	Source string
	PNG    []byte
}

func encodeDisk(e diskEntry) []byte {
	src := e.Source
	if len(src) > 255 {
		src = src[:255]
	}
	out := make([]byte, 0, 4+len(src)+len(e.PNG))
	flags := byte(0)
	if e.Slim {
		flags = 1
	}
	out = append(out, diskMagic, byte(e.Status), flags, byte(len(src)))
	out = append(out, src...)
	return append(out, e.PNG...)
}

func decodeDisk(data []byte) (diskEntry, bool) {
	if len(data) < 4 || data[0] != diskMagic || len(data) < 4+int(data[3]) {
		return diskEntry{}, false
	}
	n := int(data[3])
	return diskEntry{Status: Status(data[1]), Slim: data[2]&1 != 0, Source: string(data[4 : 4+n]), PNG: data[4+n:]}, true
}

func (s *Service) diskGet(key string) (Result, time.Duration, bool) {
	if s.disk == nil {
		return Result{}, 0, false
	}
	data, stored, ok := s.disk.Get(key)
	if !ok {
		return Result{}, 0, false
	}
	e, ok := decodeDisk(data)
	if !ok {
		return Result{}, 0, false
	}
	age := time.Since(stored)
	switch {
	case e.Status == NotFound:
		return Result{Status: NotFound}, age, true
	case e.Status != Found:
		return Result{}, 0, false
	case strings.HasPrefix(key, capeKeyPrefix):
		return Result{Status: Found, Cape: e.PNG}, age, true
	}
	sk, err := skin.Decode(e.PNG, e.Slim)
	if err != nil {
		return Result{}, 0, false
	}
	sk.Source = e.Source
	return Result{Status: Found, Skin: sk}, age, true
}

func (s *Service) diskSet(key string, r Result) {
	if s.disk == nil {
		return
	}
	e := diskEntry{Status: r.Status}
	if r.Status == Found {
		switch {
		case r.Skin != nil:
			e.PNG, e.Slim, e.Source = r.Skin.PNG, r.Skin.Slim, r.Skin.Source
		case r.Cape != nil:
			e.PNG = r.Cape
		}
	}
	if err := s.disk.Set(key, encodeDisk(e)); err != nil {
		slog.Warn("disk cache write failed", "err", err)
	}
}
