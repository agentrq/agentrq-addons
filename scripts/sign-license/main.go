// Copyright 2026 Contextual, Inc. https://agentrq.com
// This notice may not be modified or removed.
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

// Command sign-license issues an add-on license key: a JWT signed with the
// add-ons' Ed25519 private key, which each add-on's checker verifies.
//
//	go run ./scripts/sign-license -key agentrq-pro-license.key \
//	  -server agentrq.example.com -addons webhook -days 365 \
//	  -max-users 25 -max-running-agents-per-user 4
//
// The same key licenses the server itself, under the edition -type names:
// AgentRQ verifies it with the same public key, and holds the server to its
// limits. A key for the server alone names no add-on.
package main

import (
	"crypto/ed25519"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"
	"time"

	jwtv5 "github.com/golang-jwt/jwt/v5"
)

type license struct {
	Type       string   `json:"type"`
	ServerName string   `json:"serverName"`
	AddOns     []string `json:"addons"`
	// MaxUsers is how many accounts the server may have, and
	// MaxRunningAgentsPerUser how many agents one account may run at once;
	// left out, no limit.
	MaxUsers                int `json:"maxUsers,omitempty"`
	MaxRunningAgentsPerUser int `json:"maxRunningAgentsPerUser,omitempty"`
}

// editions are the types a key may have: the server's licensed editions.
var editions = []string{"commercial", "polyform-noncommercial"}

type claims struct {
	License license `json:"license"`
	jwtv5.RegisteredClaims
}

func main() {
	if err := run(os.Args[1:], os.Stdout, time.Now()); err != nil {
		fmt.Fprintln(os.Stderr, "sign-license:", err)
		os.Exit(2)
	}
}

func run(args []string, out io.Writer, now time.Time) error {
	fs := flag.NewFlagSet("sign-license", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	keyPath := fs.String("key", "", "the Ed25519 private key, PEM (openssl genpkey -algorithm ed25519)")
	server := fs.String("server", "", "the host of the server the license is for")
	addOns := fs.String("addons", "", "the add-ons it covers, comma separated; none for the server alone")
	typ := fs.String("type", "commercial", "the edition: commercial or polyform-noncommercial")
	maxUsers := fs.Int("max-users", 0, "how many accounts the server may have; 0 is no limit")
	maxAgents := fs.Int("max-running-agents-per-user", 0, "how many agents one account may run at once; 0 is no limit")
	days := fs.Int("days", 365, "how many days it lasts; 0 is forever")
	subject := fs.String("subject", "", "whom it is issued to")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *keyPath == "" || *server == "" || *days < 0 || *maxUsers < 0 || *maxAgents < 0 {
		return errors.New("-key and -server are required, and -days, -max-users and -max-running-agents-per-user may not be negative")
	}
	if !slices.Contains(editions, *typ) {
		return fmt.Errorf("-type %q is not one of %s", *typ, strings.Join(editions, ", "))
	}
	b, err := os.ReadFile(*keyPath)
	if err != nil {
		return err
	}
	key, err := privateKey(b)
	if err != nil {
		return err
	}
	list := []string{}
	for _, a := range strings.Split(*addOns, ",") {
		if a = strings.TrimSpace(a); a != "" {
			list = append(list, a)
		}
	}
	reg := jwtv5.RegisteredClaims{Subject: *subject, IssuedAt: jwtv5.NewNumericDate(now)}
	if *days > 0 {
		reg.ExpiresAt = jwtv5.NewNumericDate(now.AddDate(0, 0, *days))
	}
	// An Ed25519 key always signs: SignedString fails only on a key of
	// another kind, which privateKey refuses.
	token, _ := jwtv5.NewWithClaims(jwtv5.SigningMethodEdDSA, claims{
		License: license{Type: *typ, ServerName: *server, AddOns: list,
			MaxUsers: *maxUsers, MaxRunningAgentsPerUser: *maxAgents},
		RegisteredClaims: reg,
	}).SignedString(key)
	_, err = fmt.Fprintln(out, token)
	return err
}

func privateKey(b []byte) (ed25519.PrivateKey, error) {
	block, _ := pem.Decode(b)
	if block == nil || block.Type != "PRIVATE KEY" {
		return nil, errors.New("the key is not a PEM private key")
	}
	k, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		return nil, err
	}
	ed, ok := k.(ed25519.PrivateKey)
	if !ok {
		return nil, errors.New("the key is not an Ed25519 key")
	}
	return ed, nil
}
