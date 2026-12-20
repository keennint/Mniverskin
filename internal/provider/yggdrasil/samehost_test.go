package yggdrasil

import "testing"

func TestSameHost(t *testing.T) {
	cl := &Client{host: "littleskin.cn"}
	cases := []struct {
		raw string
		ok  bool
	}{
		{"https://littleskin.cn/textures/x.png", true},
		{"https://LITTLESKIN.CN/textures/x.png", true}, // RFC 952/1123: hostnames are case-insensitive
		{"http://littleskin.cn/textures/x.png", true},
		{"https://evil.com/textures/x.png", false},
		{"https://littleskin.cn:443/textures/x.png", false}, // explicit default port counts as another host (fails closed)
		{"ftp://littleskin.cn/textures/x.png", false},
		{"", false},
	}
	for _, tc := range cases {
		got, ok := cl.sameHost(tc.raw)
		if ok != tc.ok || (tc.ok && got != tc.raw) {
			t.Errorf("sameHost(%q) = %q, %v; want ok %v", tc.raw, got, ok, tc.ok)
		}
	}
}
