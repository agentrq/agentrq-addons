// Copyright 2026 Contextual, Inc. https://agentrq.com
// This notice may not be modified or removed.
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

// Package webhook is the webhooks add-on: a workspace sends its events to
// the endpoints it registers, signed as Standard Webhooks signs them. A
// server built with it imports it for its init.
package webhook

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	webhookctrl "github.com/agentrq/agentrq-pro/webhook/internal/controller"
	"github.com/agentrq/agentrq-pro/webhook/internal/handler"
	"github.com/agentrq/agentrq-pro/webhook/internal/license"
	"github.com/agentrq/agentrq-pro/webhook/internal/model"
	"github.com/agentrq/agentrq-pro/webhook/internal/repository"
	"github.com/agentrq/agentrq-pro/webhook/internal/webhookmcp"
	"github.com/agentrq/agentrq/backend/addon"
	"github.com/mustafaturan/fq"
	zlog "github.com/rs/zerolog/log"
)

// block is the add-on's config block.
const block = "webhooks"

// defaults seed the add-on's block. allowPrivateNetworks lets a webhook
// reach private addresses, and plain http, for a server whose receivers are
// on its own network; loopback is refused either way. licenseKey is the
// commercial license's key, which an admin may also paste on the config
// page: without one, the add-on runs for noncommercial use.
const defaults = `enabled: ${AGENTRQ_WEBHOOKS_ENABLED:false}
allowPrivateNetworks: ${AGENTRQ_WEBHOOKS_ALLOW_PRIVATE_NETWORKS:false}
licenseKey: ${AGENTRQ_ADDONS_WEBHOOKS_LICENSE_KEY:}
`

// AddOn is the add-on as it registers.
var AddOn = addon.AddOn{
	Name:       "webhook",
	Block:      block,
	Defaults:   []byte(defaults),
	Models:     []any{&model.Webhook{}, &model.WebhookDelivery{}},
	Check:      check,
	Build:      build,
	Telemetry:  webhookctrl.Telemetry,
	License:    "PolyForm Noncommercial License 1.0.0",
	LicenseURL: "https://github.com/agentrq/agentrq-pro/blob/main/LICENSE.md",
	// Whom to ask for a commercial license.
	LicenseEmail:   "hi@agentrq.com",
	LicenseSubject: "Commercial License for Webhooks Add-on",
}

func init() { addon.Register(AddOn) }

// config is the add-on's block.
type config struct {
	AllowPrivateNetworks bool   `yaml:"allowPrivateNetworks"`
	LicenseKey           string `yaml:"licenseKey"`
}

// now is the clock license keys are checked by, and checkLicense the
// check; tests replace them.
var (
	now          = time.Now
	checkLicense = license.Check
)

// check refuses a block an admin may not save: one whose license key is
// set and is not genuine, or not for this add-on. AgentRQ runs it at every
// start too, so a key that has merely ended passes: it must not stop the
// server, and the start logs it. Which server the key is for is checked at
// the start, where the server's host is known.
func check(c addon.Config) error {
	var cfg config
	if err := c.Populate(block, &cfg); err != nil {
		return err
	}
	if strings.TrimSpace(cfg.LicenseKey) == "" {
		return nil
	}
	_, err := checkLicense(cfg.LicenseKey, now())
	if errors.Is(err, license.ErrNotCurrent) {
		return nil
	}
	return err
}

// licensed logs whether the server runs the add-on under a commercial
// license, which its terms need for any commercial use, and reports it.
// Without a key that verifies for this server, the add-on still runs: the
// PolyForm Noncommercial License lets anyone use it for noncommercial ends.
func licensed(key, origin string) bool {
	if strings.TrimSpace(key) == "" {
		zlog.Info().Msg("[webhook] no license key: the add-on is for noncommercial use only (PolyForm Noncommercial License 1.0.0); for a commercial license, email hi@agentrq.com")
		return false
	}
	l, err := checkLicense(key, now())
	if err == nil {
		err = l.For(hostOf(origin))
	}
	if err != nil {
		zlog.Warn().Err(err).Msg("[webhook] the license key is refused: the add-on is for noncommercial use only")
		return false
	}
	ev := zlog.Info().Str("server", l.ServerName).Str("type", l.Type)
	if !l.ExpiresAt.IsZero() {
		ev = ev.Time("until", l.ExpiresAt)
	}
	ev.Msg("[webhook] licensed")
	return true
}

// keyFor is the add-on's own license key, or else the server's: one key from
// Contextual, Inc. may license the server and its add-ons together.
func keyFor(own, server string) string {
	return cmp.Or(strings.TrimSpace(own), strings.TrimSpace(server))
}

// hostOf is the host of the server's origin, which a license names.
func hostOf(origin string) string {
	u, err := url.Parse(origin)
	if err != nil {
		return ""
	}
	return u.Hostname()
}

// openQueue opens the deliveries' queue, on disk under the add-on's folder.
var openQueue = func(dir string) (fq.FileQueue, error) {
	dir = filepath.Join(dir, "queue")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	return fq.New(fq.Params{Path: dir, Queues: webhookctrl.Queues})
}

// stop waits for the controller to finish, or for ctx, then closes the
// queue. What it cuts short stays held on disk for the next start.
func stop(ctx context.Context, ctrl webhookctrl.Controller, queue fq.FileQueue) error {
	done := make(chan struct{})
	go func() {
		ctrl.Wait()
		close(done)
	}()
	var err error
	select {
	case <-done:
	case <-ctx.Done():
		err = ctx.Err()
	}
	// Closed whatever the deadline: it flushes what was pushed.
	queue.Close(context.WithoutCancel(ctx))
	return err
}

func build(h addon.Host) (addon.Parts, error) {
	var cfg config
	if err := h.Config.Populate(block, &cfg); err != nil {
		return addon.Parts{}, err
	}
	licensed(keyFor(cfg.LicenseKey, h.LicenseKey), h.Origin)
	heldDir := filepath.Join(h.DataDir, "held")
	if err := os.MkdirAll(heldDir, 0o700); err != nil {
		return addon.Parts{}, fmt.Errorf("webhook held deliveries: %w", err)
	}
	queue, err := openQueue(h.DataDir)
	if err != nil {
		return addon.Parts{}, fmt.Errorf("webhook queue: %w", err)
	}
	ctrl := webhookctrl.New(webhookctrl.Params{
		Repository: repository.New(h.DB),
		Host:       h,
		Queue:      queue,
		Held:       heldDir,
		Settings:   webhookctrl.Settings{AllowPrivateNetworks: cfg.AllowPrivateNetworks},
	})
	return addon.Parts{
		Routes: handler.Routes(ctrl, h.UserID),
		// The supervisor's only: a workspace's agent never manages where
		// its events go.
		SupervisorTools:        []addon.Tool{webhookmcp.Tool(ctrl)},
		SupervisorInstructions: webhookmcp.Instructions,
		Start:                  ctrl.Start,
		Stop: func(ctx context.Context) error {
			return stop(ctx, ctrl, queue)
		},
	}, nil
}
