package metrics

import (
	"testing"
	"time"
)

func TestPhases(t *testing.T) {
	Reset()
	for i := 1; i <= 100; i++ {
		ObservePhase("a", time.Duration(i)*time.Millisecond)
	}
	ObservePhase("b", time.Second)
	ps := Phases()
	if len(ps) != 2 || ps[0].Name != "b" {
		t.Fatalf("slowest first: %+v", ps)
	}
	a := ps[1]
	if a.Count != 100 || a.AvgMs < 50 || a.AvgMs > 51 || a.P95Ms < 95 || a.P95Ms > 97 || a.MaxMs != 100 {
		t.Fatalf("bad stats: %+v", a)
	}
}
