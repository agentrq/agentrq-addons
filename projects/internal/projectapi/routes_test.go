// Copyright 2026 Contextual, Inc. https://agentrq.com
// This notice may not be modified or removed.
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

package projectapi

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"testing"

	"github.com/agentrq/agentrq-pro/projects/internal/projectentity"
	"github.com/agentrq/agentrq/backend/addon"
)

// A refusal is answered as AgentRQ answers a team request's.
func TestTeamErrorBody(t *testing.T) {
	for _, c := range []struct {
		err    error
		status int
		body   string
	}{
		{&projectentity.TeamVersionError{Version: 4, Of: "issue"}, http.StatusConflict,
			`{"error":{"message":"someone changed this issue: reload it and try again","code":409},"conflict":true,"version":4}`},
		{fmt.Errorf("wrapped: %w", projectentity.ErrNotFound), http.StatusNotFound, `{"error":{"message":"not found","code":404}}`},
		{&projectentity.TeamError{Kind: projectentity.TeamInvalid, Message: "bad"}, http.StatusUnprocessableEntity, `{"error":{"message":"bad","code":422}}`},
		{&projectentity.TeamError{Kind: projectentity.TeamConflict, Message: "taken"}, http.StatusConflict, `{"error":{"message":"taken","code":409}}`},
		{&projectentity.TeamError{Kind: projectentity.TeamThrottled, Message: "slow"}, http.StatusTooManyRequests, `{"error":{"message":"slow","code":429}}`},
		{fmt.Errorf("create task: %w", &addon.Refusal{Status: http.StatusTooManyRequests, Message: "rate limit exceeded"}), http.StatusTooManyRequests,
			`{"error":{"message":"rate limit exceeded","code":429}}`},
		{errors.New("db down"), http.StatusInternalServerError, `{"error":{"message":"internal server error","code":500}}`},
	} {
		b, status := teamErrorBody(c.err)
		if status != c.status || string(b) != c.body {
			t.Errorf("%v answered %d %s, want %d %s", c.err, status, b, c.status, c.body)
		}
		if !json.Valid(b) {
			t.Errorf("%v answered %s", c.err, b)
		}
	}
}
