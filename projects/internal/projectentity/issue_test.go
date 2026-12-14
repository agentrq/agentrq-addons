// Copyright 2026 Contextual, Inc. https://agentrq.com
// This notice may not be modified or removed.
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

package projectentity

import (
	"testing"

	"github.com/agentrq/agentrq-pro/projects/internal/projectevent"
)

// Every status reads back from its name, every history action has a name of
// its own, and anything else is unknown.
func TestIssueEnumNames(t *testing.T) {
	seen := map[string]bool{}
	for s := IssueStatusUnknown + 1; s <= IssueStatusRejected; s++ {
		if name := s.String(); name == "unknown" || seen[name] || ParseIssueStatus(name) != s {
			t.Errorf("status %d is named %q, which reads back as %d", s, name, ParseIssueStatus(name))
		} else {
			seen[name] = true
		}
	}
	if IssueStatusUnknown.String() != "unknown" || (IssueStatusRejected+1).String() != "unknown" || ParseIssueStatus("done") != IssueStatusUnknown {
		t.Error("an unknown status has a name, or a name an unknown status")
	}
	for a := IssueActionUnknown + 1; a <= IssueActionBlocksRemoved; a++ {
		if name := a.String(); name == "unknown" || seen[name] {
			t.Errorf("action %d is named %q", a, name)
		} else {
			seen[name] = true
		}
	}
	if (IssueActionBlocksRemoved + 1).String() != "unknown" {
		t.Error("an unknown action has a name")
	}
	for a, want := range map[projectevent.Action]string{projectevent.ActionIssueCreate: "issue_create", projectevent.ActionIssueUpdate: "issue_update", projectevent.ActionIssueDelete: "issue_delete",
		projectevent.ActionIssueWorkOn: "issue_work_on", projectevent.ActionIssueTaskUnlink: "issue_task_unlink", projectevent.ActionIssueSync: "issue_sync",
		projectevent.ActionIssueLinkAdd: "issue_link_add", projectevent.ActionIssueLinkRemove: "issue_link_remove", projectevent.ActionIssueLinkCopy: "issue_link_copy",
		projectevent.ActionIssueBlockerAdd: "issue_blocker_add", projectevent.ActionIssueBlockerRemove: "issue_blocker_remove"} {
		if a.String() != want {
			t.Errorf("action %s is %q, want %q", a, a.String(), want)
		}
	}
	for src, want := range map[IssueLinkSource]string{IssueLinkSourceUnknown: "unknown", IssueLinkSourceManual: "manual", IssueLinkSourceAuto: "auto"} {
		if src.String() != want {
			t.Errorf("source %d is %q, want %q", src, src.String(), want)
		}
	}
}

// A task's role reads by its name, empty as build; any other is refused.
func TestParseIssueTaskRole(t *testing.T) {
	for in, want := range map[string]IssueTaskRole{"": IssueTaskRoleBuild, "build": IssueTaskRoleBuild, "review": IssueTaskRoleReview, "fix": IssueTaskRoleFix} {
		if got, ok := ParseIssueTaskRole(in); !ok || got != want {
			t.Errorf("%q read as %q, %v", in, got, ok)
		}
	}
	if got, ok := ParseIssueTaskRole("Review"); ok {
		t.Errorf("Review read as %q", got)
	}
}
