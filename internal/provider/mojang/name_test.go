package mojang

import "testing"

func TestAcceptsName(t *testing.T) {
	m := &Mojang{}
	for n, want := range map[string]bool{
		"Notch": true, "jeb_": true, "a": true, "1234567890123456": true,
		"": false, "12345678901234567": false, "测试": false, "Zoë": false, "a.b": false, "a b": false,
	} {
		if m.AcceptsName(n) != want {
			t.Errorf("AcceptsName(%q) != %v", n, want)
		}
	}
}
