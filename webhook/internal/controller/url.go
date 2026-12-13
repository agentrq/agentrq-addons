// Copyright 2026 Contextual, Inc. https://agentrq.com
// This notice may not be modified or removed.
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

package controller

import (
	"net"
	"strings"
)

// isLoopbackHost is a URL host naming the server's own machine: localhost,
// a name under it (RFC 6761), or a loopback address. The dialer refuses any
// other name that resolves to one; this says so before anything is saved.
func isLoopbackHost(host string) bool {
	h := strings.TrimSuffix(strings.ToLower(host), ".")
	if h == "localhost" || strings.HasSuffix(h, ".localhost") {
		return true
	}
	ip := net.ParseIP(h)
	return ip != nil && isLoopback(ip)
}

// isLoopback is an address on the server's own machine; 0.0.0.0 and :: reach
// it too. The host's client refuses them on every connection; this refuses
// the URL up front.
func isLoopback(ip net.IP) bool { return ip.IsLoopback() || ip.IsUnspecified() }
