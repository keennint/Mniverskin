package api

import "testing"

func TestParseFrameBounds(t *testing.T) {
	cases := []struct {
		name    string
		q       map[string]string
		wantErr bool
		scale   float64
		dx, dy  int
	}{
		{"defaults", nil, false, 1, 0, 0},
		{"min scale", map[string]string{"scale": "0.1"}, false, 0.1, 0, 0},
		{"max scale", map[string]string{"scale": "4"}, false, 4, 0, 0},
		{"scale too small", map[string]string{"scale": "0.05"}, true, 0, 0, 0},
		{"scale too big", map[string]string{"scale": "4.01"}, true, 0, 0, 0},
		{"scale NaN", map[string]string{"scale": "NaN"}, true, 0, 0, 0},
		{"scale junk", map[string]string{"scale": "abc"}, true, 0, 0, 0},
		{"offset max", map[string]string{"x": "2048", "y": "-2048"}, false, 1, 2048, -2048},
		{"x too big", map[string]string{"x": "2049"}, true, 0, 0, 0},
		{"x too small", map[string]string{"x": "-2049"}, true, 0, 0, 0},
		{"y too big", map[string]string{"y": "2049"}, true, 0, 0, 0},
		{"y junk", map[string]string{"y": "1.5"}, true, 0, 0, 0},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			scale, dx, dy, err := parseFrame(func(k string) string { return c.q[k] })
			if (err != nil) != c.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, c.wantErr)
			}
			if !c.wantErr && (scale != c.scale || dx != c.dx || dy != c.dy) {
				t.Fatalf("got %v %d %d, want %v %d %d", scale, dx, dy, c.scale, c.dx, c.dy)
			}
		})
	}
}
