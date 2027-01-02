// +----------------------------------------------------------------------
// | LionRPA
// +----------------------------------------------------------------------
// | Copyright (c) 2026 darkerjoe
// +----------------------------------------------------------------------
// | Licensed ( MIT )
// +----------------------------------------------------------------------
// | Description: netutil/clientip_test
// +----------------------------------------------------------------------
package netutil

import "testing"

func TestClientIP(t *testing.T) {
	trusted, err := ParseTrustedProxies([]string{"127.0.0.1/32", "::1/128"})
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name         string
		remote       string
		forwardedFor string
		want         string
	}{
		{"direct", "203.0.113.9:1234", "", "203.0.113.9"},
		{"untrusted ignores forwarded", "203.0.113.9:1234", "198.51.100.7", "203.0.113.9"},
		{"trusted uses forwarded", "127.0.0.1:1234", "203.0.113.9", "203.0.113.9"},
		{"spoofed prefix", "127.0.0.1:1234", "198.51.100.7, 203.0.113.9", "203.0.113.9"},
		{"trusted chain", "127.0.0.1:1234", "198.51.100.7, 127.0.0.1, 203.0.113.9", "203.0.113.9"},
		{"only trusted entries", "127.0.0.1:1234", "127.0.0.1", "127.0.0.1"},
		{"invalid forwarded", "127.0.0.1:1234", "203.0.113.9, bad", "127.0.0.1"},
		{"ipv6", "[::1]:1234", "2001:db8::5", "2001:db8::5"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := ClientIP(tc.remote, tc.forwardedFor, trusted); got != tc.want {
				t.Fatalf("ClientIP = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestParseTrustedProxiesRejectsInvalid(t *testing.T) {
	for _, value := range []string{"", "not-an-ip", "10.0.0.0/99"} {
		if _, err := ParseTrustedProxies([]string{value}); err == nil {
			t.Fatalf("invalid trusted proxy %q accepted", value)
		}
	}
}
