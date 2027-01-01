// Copyright 2025 NAEOS contributors
// SPDX-License-Identifier: Apache-2.0

package api

import (
	"net/http/httptest"
	"net/netip"
	"testing"
)

func TestParseTrustedProxyCIDRs(t *testing.T) {
	got, err := parseTrustedProxyCIDRs("192.0.2.7/24, 2001:db8::/32")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].String() != "192.0.2.0/24" || got[1].String() != "2001:db8::/32" {
		t.Fatalf("unexpected parsed prefixes: %v", got)
	}
	if _, err := parseTrustedProxyCIDRs("192.0.2.0/24,not-a-cidr"); err == nil {
		t.Fatal("expected malformed CIDR to fail parsing")
	}
}

func TestClientIPIgnoresForwardedHeaderFromUntrustedPeer(t *testing.T) {
	req := httptest.NewRequest("GET", "/", nil)
	req.RemoteAddr = "203.0.113.9:4321"
	req.Header.Set("X-Forwarded-For", "198.51.100.8")
	got := clientIP(req, []netip.Prefix{netip.MustParsePrefix("192.0.2.0/24")})
	if want := netip.MustParseAddr("203.0.113.9"); got != want {
		t.Fatalf("clientIP() = %s, want direct peer %s", got, want)
	}
}

func TestClientIPWalksTrustedProxyChainFromRight(t *testing.T) {
	req := httptest.NewRequest("GET", "/", nil)
	req.RemoteAddr = "192.0.2.10:443"
	req.Header.Set("X-Forwarded-For", "198.51.100.7, 192.0.2.20")
	trusted := []netip.Prefix{netip.MustParsePrefix("192.0.2.0/24")}
	got := clientIP(req, trusted)
	if want := netip.MustParseAddr("198.51.100.7"); got != want {
		t.Fatalf("clientIP() = %s, want original client %s", got, want)
	}
}

func TestClientIPMalformedForwardedChainFallsBackToPeer(t *testing.T) {
	req := httptest.NewRequest("GET", "/", nil)
	req.RemoteAddr = "192.0.2.10:443"
	req.Header.Set("X-Forwarded-For", "198.51.100.7, attacker-value")
	trusted := []netip.Prefix{netip.MustParsePrefix("192.0.2.0/24")}
	got := clientIP(req, trusted)
	if want := netip.MustParseAddr("192.0.2.10"); got != want {
		t.Fatalf("clientIP() = %s, want direct peer %s", got, want)
	}
}

func TestClientIPSupportsIPv6(t *testing.T) {
	req := httptest.NewRequest("GET", "/", nil)
	req.RemoteAddr = "[2001:db8:1::10]:443"
	req.Header.Set("X-Forwarded-For", "2001:db8:2::7")
	trusted := []netip.Prefix{netip.MustParsePrefix("2001:db8:1::/48")}
	got := clientIP(req, trusted)
	if want := netip.MustParseAddr("2001:db8:2::7"); got != want {
		t.Fatalf("clientIP() = %s, want forwarded IPv6 client %s", got, want)
	}
}
