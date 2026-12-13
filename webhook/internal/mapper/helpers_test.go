// Copyright 2026 Contextual, Inc. https://agentrq.com
// This notice may not be modified or removed.
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

package mapper

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gofiber/fiber/v3"
)

func jsonRequest(target, body string) *http.Request {
	req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body))
	req.URL.Opaque = target
	req.Header.Set(fiber.HeaderContentType, fiber.MIMEApplicationJSON)
	return req
}

// mapRequest runs fn in a Fiber handler mounted on route and returns what it
// mapped req to.
func mapRequest[T any](t *testing.T, route string, req *http.Request, fn func(fiber.Ctx) T) T {
	t.Helper()
	app := fiber.New(fiber.Config{Immutable: true})
	var got T
	ran := false
	app.All(route, func(c fiber.Ctx) error {
		got, ran = fn(c), true
		return nil
	})
	resp, err := app.Test(req, fiber.TestConfig{Timeout: 0, FailOnTimeout: false})
	if err != nil {
		t.Fatalf("request %s: %v", req.RequestURI, err)
	}
	resp.Body.Close()
	if !ran {
		t.Fatalf("route %s did not match %s (status %d)", route, req.RequestURI, resp.StatusCode)
	}
	return got
}
