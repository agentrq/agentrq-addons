// Copyright 2026 Contextual, Inc. https://agentrq.com
// This notice may not be modified or removed.
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

package webhook

import (
	"context"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/agentrq/agentrq-addons/webhook/internal/license"
	"github.com/agentrq/agentrq/backend/addon"
	"github.com/gofiber/fiber/v3"
	"github.com/mustafaturan/fq"
	"gopkg.in/yaml.v3"
)

// yamlConfig is a block read from YAML, or a failure.
type yamlConfig struct {
	yaml string
	err  error
}

func (c yamlConfig) Populate(block string, v any) error {
	if c.err != nil {
		return c.err
	}
	if block != "webhooks" {
		return errors.New("read the " + block + " block")
	}
	return yaml.Unmarshal([]byte(c.yaml), v)
}

func TestItRegisters(t *testing.T) {
	var got *addon.AddOn
	for _, a := range addon.Registered() {
		if a.Name == "webhook" {
			got = &a
		}
	}
	if got == nil {
		t.Fatal("the webhook add-on is not registered")
	}
	if got.Block != "webhooks" || got.License != "PolyForm Noncommercial License 1.0.0" || got.LicenseURL == "" || got.LicenseEmail != "hi@agentrq.com" || got.LicenseSubject != "Commercial License for Webhooks Add-on" || len(got.Models) != 2 {
		t.Errorf("registered as %+v", *got)
	}
	names := map[string]bool{}
	for _, a := range got.Telemetry {
		names[a.Name] = a.NotStored
	}
	if len(names) != 6 || names["create"] || !names["deliver_succeeded"] || !names["deliver_failed"] {
		t.Errorf("telemetry = %+v", got.Telemetry)
	}
	var def map[string]any
	if err := yaml.Unmarshal(got.Defaults, &def); err != nil || def["enabled"] != false {
		t.Errorf("defaults = %v, %v", def, err)
	}
}

// fakeLicense makes a key "good" a license for agentrq.example.com, and
// any other a refusal.
func fakeLicense(t *testing.T, until time.Time) {
	t.Helper()
	real := checkLicense
	t.Cleanup(func() { checkLicense = real })
	checkLicense = func(key string, _ time.Time) (license.License, error) {
		if key != "good" {
			return license.License{}, license.ErrNotThisAddOn
		}
		return license.License{Type: "commercial", ServerName: "agentrq.example.com", AddOns: []string{"webhook"}, ExpiresAt: until}, nil
	}
}

func TestCheck(t *testing.T) {
	fakeLicense(t, time.Time{})
	for block, ok := range map[string]bool{
		"allowPrivateNetworks: true": true,
		"licenseKey: good":           true,
		"licenseKey: '  '":           true,
		"licenseKey: forged":         false,
		"allowPrivateNetworks: [1]":  false,
	} {
		if err := check(yamlConfig{yaml: block}); (err == nil) != ok {
			t.Errorf("%q: err = %v", block, err)
		}
	}
}

func TestLicensed(t *testing.T) {
	fakeLicense(t, time.Time{})
	for _, c := range []struct {
		key, origin string
		want        bool
	}{
		{"", "https://agentrq.example.com", false},
		{"forged", "https://agentrq.example.com", false},
		{"good", "https://other.example.com", false},
		{"good", "https://agentrq.example.com:8443", true},
		{"good", "%zz", false},
	} {
		if got := licensed(c.key, c.origin); got != c.want {
			t.Errorf("licensed(%q, %q) = %v", c.key, c.origin, got)
		}
	}
	fakeLicense(t, time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC))
	if !licensed("good", "https://agentrq.example.com") {
		t.Error("a license that ends was refused")
	}
}

func host(t *testing.T, c addon.Config) addon.Host {
	return addon.Host{
		Config:     c,
		DataDir:    t.TempDir(),
		UserID:     func(fiber.Ctx) string { return "" },
		HTTPClient: func(addon.HTTPOptions) *http.Client { return http.DefaultClient },
	}
}

func TestBuild(t *testing.T) {
	h := host(t, yamlConfig{yaml: "enabled: true\nallowPrivateNetworks: true"})
	parts, err := build(h)
	if err != nil {
		t.Fatal(err)
	}
	if parts.Routes == nil || parts.Start == nil || parts.Stop == nil {
		t.Fatalf("parts = %+v", parts)
	}
	if fi, err := os.Stat(filepath.Join(h.DataDir, "queue")); err != nil || !fi.IsDir() || fi.Mode().Perm() != 0o700 {
		t.Errorf("queue folder = %v, %v", fi, err)
	}
	if err := parts.Stop(context.Background()); err != nil {
		t.Errorf("stop = %v", err)
	}
}

func TestBuildFails(t *testing.T) {
	if _, err := build(host(t, yamlConfig{err: errors.New("unreadable")})); err == nil {
		t.Error("an unreadable block built")
	}

	h := host(t, yamlConfig{})
	if err := os.WriteFile(filepath.Join(h.DataDir, "queue"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := build(h); err == nil {
		t.Error("built with no folder for the queue")
	}

	open := openQueue
	t.Cleanup(func() { openQueue = open })
	openQueue = func(string) (fq.FileQueue, error) { return nil, errors.New("no queue") }
	if _, err := build(host(t, yamlConfig{})); err == nil || err.Error() != "webhook queue: no queue" {
		t.Errorf("with the queue failing = %v", err)
	}
}
