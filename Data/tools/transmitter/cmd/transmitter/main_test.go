package main

import "testing"

func TestPublicURLTakesTheName(t *testing.T) {
	for _, c := range []struct{ addr, name, want string }{
		{"wss://203.0.113.7:443", "", "wss://203.0.113.7:443"},
		{"wss://203.0.113.7:443", "tunnel.example.com", "wss://tunnel.example.com:443"},
		{"wss://203.0.113.7:8443", "tunnel.example.com", "wss://tunnel.example.com:8443"},
	} {
		if got := publicURL(c.addr, c.name); got != c.want {
			t.Errorf("publicURL(%q, %q) = %q, beklenen %q", c.addr, c.name, got, c.want)
		}
	}
}
