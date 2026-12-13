// Copyright 2026 Contextual, Inc. https://agentrq.com
// This notice may not be modified or removed.
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

// Command sign-license issues an add-on license key: a JWT signed with the
// add-ons' Ed25519 private key, which each add-on's checker verifies.
//
//	go run ./scripts/sign-license -key agentrq-addons-license.key \
//	  -server agentrq.example.com -addons webhook -days 365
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
	"strings"
	"time"

	jwtv5 "github.com/golang-jwt/jwt/v5"
)

type license struct {
	Type       string   `json:"type"`
	ServerName string   `json:"serverName"`
	AddOns     []string `json:"addons"`
}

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
	addOns := fs.String("addons", "", "the add-ons it covers, comma separated")
	typ := fs.String("type", "commercial", "the license's type")
	days := fs.Int("days", 365, "how many days it lasts; 0 is forever")
	subject := fs.String("subject", "", "whom it is issued to")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *keyPath == "" || *server == "" || *addOns == "" || *days < 0 {
		return errors.New("-key, -server and -addons are required, and -days may not be negative")
	}
	b, err := os.ReadFile(*keyPath)
	if err != nil {
		return err
	}
	key, err := privateKey(b)
	if err != nil {
		return err
	}
	var list []string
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
		License:          license{Type: *typ, ServerName: *server, AddOns: list},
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
