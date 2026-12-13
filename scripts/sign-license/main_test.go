// Copyright 2026 Contextual, Inc. https://agentrq.com
// This notice may not be modified or removed.
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

package main

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	jwtv5 "github.com/golang-jwt/jwt/v5"
)

var now = time.Date(2026, 12, 13, 10, 0, 0, 0, time.UTC)

func writeKey(t *testing.T, k any) string {
	t.Helper()
	der, err := x509.MarshalPKCS8PrivateKey(k)
	if err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(t.TempDir(), "k.pem")
	if err := os.WriteFile(p, pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestRunSigns(t *testing.T) {
	pub, priv, _ := ed25519.GenerateKey(rand.Reader)
	path := writeKey(t, priv)
	for _, days := range []string{"30", "0"} {
		var out bytes.Buffer
		if err := run([]string{"-key", path, "-server", "agentrq.example.com", "-addons", " webhook, ,notes", "-days", days, "-subject", "Acme"}, &out, now); err != nil {
			t.Fatal(err)
		}
		var c claims
		if _, err := jwtv5.ParseWithClaims(strings.TrimSpace(out.String()), &c, func(*jwtv5.Token) (any, error) { return pub, nil },
			jwtv5.WithTimeFunc(func() time.Time { return now })); err != nil {
			t.Fatal(err)
		}
		if c.License.ServerName != "agentrq.example.com" || len(c.License.AddOns) != 2 || c.License.AddOns[0] != "webhook" || c.License.Type != "commercial" || c.Subject != "Acme" {
			t.Errorf("claims = %+v", c)
		}
		if (days == "0") != (c.ExpiresAt == nil) || (days == "30" && !c.ExpiresAt.Time.Equal(now.AddDate(0, 0, 30))) {
			t.Errorf("-days %s: expires %v", days, c.ExpiresAt)
		}
	}
}

type failingWriter struct{}

func (failingWriter) Write([]byte) (int, error) { return 0, errors.New("closed") }

func TestRunRefuses(t *testing.T) {
	_, priv, _ := ed25519.GenerateKey(rand.Reader)
	good := writeKey(t, priv)
	ec, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	notEd := writeKey(t, ec)
	dir := t.TempDir()
	notPEM := filepath.Join(dir, "x")
	_ = os.WriteFile(notPEM, []byte("garbage"), 0o600)
	badDER := filepath.Join(dir, "y")
	_ = os.WriteFile(badDER, pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: []byte{1}}), 0o600)
	base := func(key string) []string { return []string{"-key", key, "-server", "s", "-addons", "webhook"} }
	for name, args := range map[string][]string{
		"an unknown flag":   {"-nope"},
		"no key":            {"-server", "s", "-addons", "webhook"},
		"negative days":     append(base(good), "-days", "-1"),
		"negative users":    append(base(good), "-max-users", "-1"),
		"negative agents":   append(base(good), "-max-running-agents-per-user", "-1"),
		"an unknown type":   append(base(good), "-type", "gpl"),
		"a missing key":     base(filepath.Join(dir, "none")),
		"a key not PEM":     base(notPEM),
		"a key not PKCS #8": base(badDER),
		"a key not Ed25519": base(notEd),
	} {
		if err := run(args, &bytes.Buffer{}, now); err == nil {
			t.Errorf("%s: signed", name)
		}
	}
	if err := run(base(good), failingWriter{}, now); err == nil {
		t.Error("a failed write passed")
	}
}

func TestRunSignsLimitsAndAServerAlone(t *testing.T) {
	pub, priv, _ := ed25519.GenerateKey(rand.Reader)
	var out bytes.Buffer
	if err := run([]string{"-key", writeKey(t, priv), "-server", "s", "-type", "polyform-noncommercial",
		"-max-users", "25", "-max-running-agents-per-user", "4"}, &out, now); err != nil {
		t.Fatal(err)
	}
	var c claims
	if _, err := jwtv5.ParseWithClaims(strings.TrimSpace(out.String()), &c, func(*jwtv5.Token) (any, error) { return pub, nil },
		jwtv5.WithTimeFunc(func() time.Time { return now })); err != nil {
		t.Fatal(err)
	}
	if c.License.Type != "polyform-noncommercial" || c.License.MaxUsers != 25 || c.License.MaxRunningAgentsPerUser != 4 ||
		c.License.AddOns == nil || len(c.License.AddOns) != 0 {
		t.Errorf("claims = %+v", c.License)
	}
}
