package metrics

import (
	"sort"
	"time"
)

const phaseSamples = 512

// Phase summarises how long one step of serving a request takes.
type Phase struct {
	Name  string  `json:"name"`
	Count uint64  `json:"count"`
	AvgMs float64 `json:"avgMs"`
	P95Ms float64 `json:"p95Ms"` // over the most recent samples
	MaxMs float64 `json:"maxMs"`
}

type phaseStats struct {
	count   uint64
	total   time.Duration
	max     time.Duration
	samples [phaseSamples]time.Duration
	next    int
	filled  bool
}

var phases = map[string]*phaseStats{}

// ObservePhase records how long one named step of a request took.
func ObservePhase(name string, d time.Duration) {
	mu.Lock()
	p := phases[name]
	if p == nil {
		p = &phaseStats{}
		phases[name] = p
	}
	p.count++
	p.total += d
	p.max = max(p.max, d)
	p.samples[p.next] = d
	p.next = (p.next + 1) % phaseSamples
	if p.next == 0 {
		p.filled = true
	}
	mu.Unlock()
}

func ms(d time.Duration) float64 { return float64(d.Microseconds()) / 1000 }

// Phases returns a snapshot sorted by average time, slowest first.
func Phases() []Phase {
	mu.Lock()
	defer mu.Unlock()
	out := make([]Phase, 0, len(phases))
	for n, p := range phases {
		k := p.next
		if p.filled {
			k = phaseSamples
		}
		s := append([]time.Duration(nil), p.samples[:k]...)
		sort.Slice(s, func(i, j int) bool { return s[i] < s[j] })
		out = append(out, Phase{Name: n, Count: p.count, AvgMs: ms(p.total) / float64(p.count),
			P95Ms: ms(s[min(len(s)-1, len(s)*95/100)]), MaxMs: ms(p.max)})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].AvgMs > out[j].AvgMs })
	return out
}
