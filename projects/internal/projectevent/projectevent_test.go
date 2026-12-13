// Copyright 2026 Contextual, Inc. https://agentrq.com
// This notice may not be modified or removed.
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

package projectevent

import (
	"regexp"
	"testing"

	"github.com/agentrq/agentrq/backend/addon"
)

// The counted actions are the telemetry's, and the two that only tell the
// pages are not among them.
func TestTelemetryIsTheCountedActions(t *testing.T) {
	tel := Telemetry()
	if len(tel) != len(counted) || tel[0].Name != "project_create" || tel[len(tel)-1].Name != "issue_blocker_remove" {
		t.Fatalf("telemetry = %+v", tel)
	}
	if !ActionIssueCreate.Counted() || ActionIssueSync.Counted() || ActionProjectPartsDrop.Counted() {
		t.Error("counted the wrong actions")
	}
	// AgentRQ refuses an add-on whose telemetry names break its pattern.
	valid := regexp.MustCompile(`^[a-z][a-z0-9_]{0,30}$`)
	seen := map[string]bool{}
	for _, a := range tel {
		if !valid.MatchString(a.Name) || seen[a.Name] || a.NotStored {
			t.Errorf("telemetry name %q", a.Name)
		}
		seen[a.Name] = true
	}
	if ActionIssueSync.String() != "issue_sync" {
		t.Errorf("name = %q", ActionIssueSync.String())
	}
}

func TestActorOf(t *testing.T) {
	if ActorOf(addon.Caller{Origin: "api"}) != ActorHuman || ActorOf(addon.Caller{Origin: "mcp"}) != ActorAgent ||
		ActorOf(addon.Caller{Origin: "api", AgentID: 3}) != ActorAgent {
		t.Error("the actor is not who made the change")
	}
}
