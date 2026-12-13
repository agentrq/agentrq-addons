// Copyright 2026 Contextual, Inc. https://agentrq.com
// This notice may not be modified or removed.
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

// Package license checks the projects add-on's license key: a JWT that
// Contextual, Inc. signs with Ed25519, which the public key below verifies.
// Each add-on has a checker of its own, so none depends on another.
package license

import (
	"crypto/ed25519"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	jwtv5 "github.com/golang-jwt/jwt/v5"
)

// AddOn is the add-on a license must name to cover this one.
const AddOn = "projects"

// publicKey verifies the add-ons' licenses. Its private key never leaves
// Contextual, Inc.
const publicKey = `-----BEGIN PUBLIC KEY-----
MCowBQYDK2VwAyEA3nRoXeRq1SyPoKMKAyCv28CNkN6kp802wXncZMCM1mw=
-----END PUBLIC KEY-----`

type (
	// License is what a key grants.
	License struct {
		Type string `json:"type"`
		// ServerName is the host of the server it is for.
		ServerName string `json:"serverName"`
		// AddOns are the add-ons it covers.
		AddOns         []string       `json:"addons"`
		Configurations map[string]any `json:"configurations,omitempty"`
		// ExpiresAt is when it ends; zero is never.
		ExpiresAt time.Time `json:"-"`
	}

	claims struct {
		License License `json:"license"`
		jwtv5.RegisteredClaims
	}

	err string
)

func (e err) Error() string { return string(e) }

const (
	ErrNoKey         err = "no license key"
	ErrNotThisAddOn  err = "the license does not cover the projects add-on"
	ErrNotThisServer err = "the license is for another server"
	// ErrNotCurrent is a key that is genuine but has ended, or not begun.
	ErrNotCurrent      err = "the license is not current"
	errMalformedPublic err = "the license public key is malformed"
)

var key = mustPublicKey(publicKey)

func mustPublicKey(s string) ed25519.PublicKey {
	k, e := parsePublicKey(s)
	if e != nil {
		panic(e)
	}
	return k
}

func parsePublicKey(s string) (ed25519.PublicKey, error) {
	block, _ := pem.Decode([]byte(s))
	if block == nil || block.Type != "PUBLIC KEY" {
		return nil, errMalformedPublic
	}
	pub, e := x509.ParsePKIXPublicKey(block.Bytes)
	if e != nil {
		return nil, e
	}
	k, ok := pub.(ed25519.PublicKey)
	if !ok {
		return nil, errMalformedPublic
	}
	return k, nil
}

// Check verifies a license key at a time: signed with the add-ons' key and
// EdDSA alone, current, and naming this add-on. For says whether it is for
// a server.
func Check(token string, now time.Time) (License, error) {
	token = strings.TrimSpace(token)
	if token == "" {
		return License{}, ErrNoKey
	}
	var c claims
	_, e := jwtv5.ParseWithClaims(token, &c, func(*jwtv5.Token) (any, error) { return key, nil },
		jwtv5.WithValidMethods([]string{jwtv5.SigningMethodEdDSA.Alg()}),
		jwtv5.WithTimeFunc(func() time.Time { return now }))
	// The signature is verified before the times are: a key that is only
	// not current is genuine, and its claims are read.
	current := !errors.Is(e, jwtv5.ErrTokenExpired) && !errors.Is(e, jwtv5.ErrTokenNotValidYet)
	if e != nil && current {
		return License{}, fmt.Errorf("license key: %w", e)
	}
	if !slices.Contains(c.License.AddOns, AddOn) {
		return License{}, ErrNotThisAddOn
	}
	if !current {
		return License{}, fmt.Errorf("license key: %w: %w", ErrNotCurrent, e)
	}
	l := c.License
	if c.ExpiresAt != nil {
		l.ExpiresAt = c.ExpiresAt.Time
	}
	return l, nil
}

// For is nil when the license is for the server whose host is serverName.
func (l License) For(serverName string) error {
	if !strings.EqualFold(l.ServerName, serverName) {
		return fmt.Errorf("%w: it names %q, and this server is %q", ErrNotThisServer, l.ServerName, serverName)
	}
	return nil
}
