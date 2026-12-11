package domain

import "testing"

func TestNormalizeTrustedProxies(t *testing.T) {
	got, err := NormalizeTrustedProxies([]string{" 10.0.0.0/8 ", "", "192.0.2.1", "not-a-cidr"})
	if err == nil {
		t.Fatal("expected an invalid CIDR error")
	}
	got, err = NormalizeTrustedProxies([]string{" 10.0.0.0/8 ", "", "192.0.2.1"})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0] != "10.0.0.0/8" || got[1] != "192.0.2.1/32" {
		t.Fatalf("got %#v", got)
	}
	empty, err := NormalizeTrustedProxies(nil)
	if err != nil || empty != nil {
		t.Fatalf("empty=%#v err=%v", empty, err)
	}
}

func TestLoginPeer_UsesForwardedHeadersOnlyFromTrustedProxies(t *testing.T) {
	trusted := []string{"10.0.0.0/8", "192.0.2.1/32"}
	cases := []struct {
		name, remote, forwarded, real string
		cidrs                         []string
		want                          string
	}{
		{name: "off ignores forwarded", remote: "10.0.0.5", forwarded: "203.0.113.9", real: "203.0.113.8", want: "10.0.0.5"},
		{name: "untrusted peer ignores headers", remote: "203.0.113.4", forwarded: "198.51.100.2", real: "198.51.100.3", cidrs: trusted, want: "203.0.113.4"},
		{name: "trusted peer uses xff", remote: "10.0.0.5:8787", forwarded: "203.0.113.9", cidrs: trusted, want: "203.0.113.9"},
		{name: "skips spoofed left address", remote: "10.0.0.5", forwarded: "198.51.100.9, 203.0.113.9", cidrs: trusted, want: "203.0.113.9"},
		{name: "skips trusted hops", remote: "10.1.1.1", forwarded: "203.0.113.9, 192.0.2.1", cidrs: trusted, want: "203.0.113.9"},
		{name: "real ip when chain empty", remote: "10.0.0.5", real: "203.0.113.7", cidrs: trusted, want: "203.0.113.7"},
		{name: "falls back to peer", remote: "10.0.0.5", cidrs: trusted, want: "10.0.0.5"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := LoginPeer(tc.remote, tc.forwarded, tc.real, tc.cidrs)
			if got != tc.want {
				t.Fatalf("got %s want %s", got, tc.want)
			}
		})
	}
}
