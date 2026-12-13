// Copyright 2026 Contextual, Inc. https://agentrq.com
// This notice may not be modified or removed.
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

// Package controller sends a workspace's events to the endpoints it
// registers, signed as Standard Webhooks signs them.
package controller

// Settings are the add-on's config, as the controller takes it.
type Settings struct {
	// AllowPrivateNetworks lets a webhook reach private addresses, and plain
	// http: for a server whose receivers are on its own network. Off, a URL
	// must be https to a public address. Loopback is refused either way.
	AllowPrivateNetworks bool
}
