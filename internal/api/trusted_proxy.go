// Copyright 2025 NAEOS contributors
// SPDX-License-Identifier: Apache-2.0

package api

import (
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"strings"
)

// parseTrustedProxyCIDRs parses a comma-separated list of trusted proxy CIDRs.
// An empty value disables forwarded-header trust.
func parseTrustedProxyCIDRs(raw string) ([]netip.Prefix, error) {
	var prefixes []netip.Prefix
	for _, item := range strings.Split(raw, ",") {
		item = strings.TrimSpace(item)
		if item == "" {
			continue
		}
		prefix, err := netip.ParsePrefix(item)
		if err != nil {
			return nil, fmt.Errorf("invalid trusted proxy CIDR %q: %w", item, err)
		}
		prefixes = append(prefixes, prefix.Masked())
	}
	return prefixes, nil
}

func isTrustedProxy(ip netip.Addr, trusted []netip.Prefix) bool {
	ip = ip.Unmap()
	for _, prefix := range trusted {
		if prefix.Contains(ip) {
			return true
		}
	}
	return false
}

// clientIP returns the direct peer address unless that peer is trusted. For a
// trusted peer, it walks X-Forwarded-For from right to left, skipping trusted
// proxy hops and selecting the first untrusted address. Malformed chains fail
// closed to the direct peer address.
func clientIP(r *http.Request, trusted []netip.Prefix) netip.Addr {
	remoteHost, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		remoteHost = r.RemoteAddr
	}
	remoteIP, err := netip.ParseAddr(strings.Trim(remoteHost, "[]"))
	if err != nil {
		return netip.Addr{}
	}
	remoteIP = remoteIP.Unmap()
	if !isTrustedProxy(remoteIP, trusted) {
		return remoteIP
	}

	forwarded := r.Header.Values("X-Forwarded-For")
	if len(forwarded) == 0 {
		return remoteIP
	}
	var chain []netip.Addr
	for _, header := range forwarded {
		for _, value := range strings.Split(header, ",") {
			ip, parseErr := netip.ParseAddr(strings.TrimSpace(value))
			if parseErr != nil {
				return remoteIP
			}
			chain = append(chain, ip.Unmap())
		}
	}
	if len(chain) == 0 {
		return remoteIP
	}

	for i := len(chain) - 1; i >= 0; i-- {
		if !isTrustedProxy(remoteIP, trusted) {
			return remoteIP
		}
		remoteIP = chain[i]
	}
	return remoteIP
}
