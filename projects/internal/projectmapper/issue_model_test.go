// Copyright 2026 Contextual, Inc. https://agentrq.com
// This notice may not be modified or removed.
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

package projectmapper

import (
	"testing"

	"github.com/agentrq/agentrq-pro/projects/internal/projectentity"
	"github.com/agentrq/agentrq-pro/projects/internal/projectmodel"
)

// Statuses and history actions map by name, both ways, and anything else
// maps to unknown.
func TestIssueEnumsMapByName(t *testing.T) {
	for s := projectentity.IssueStatusUnknown; s <= projectentity.IssueStatusRejected+1; s++ {
		m := FromIssueStatusEntityToModel(s)
		if m.String() != s.String() || FromIssueStatusModelToEntity(m).String() != s.String() {
			t.Errorf("status %v maps to %v and back to %v", s, m, FromIssueStatusModelToEntity(m))
		}
	}
	if got := FromIssueStatusModelToEntity(projectmodel.IssueStatusRejected + 1); got != projectentity.IssueStatusUnknown {
		t.Errorf("an unknown stored status maps to %v", got)
	}
	for a := projectmodel.IssueActionUnknown; a <= projectmodel.IssueActionBlocksRemoved+1; a++ {
		if e := FromIssueActionModelToEntity(a); e.String() != a.String() {
			t.Errorf("action %v maps to %v", a, e)
		}
	}
	for src := projectmodel.IssueLinkSourceUnknown; src <= projectmodel.IssueLinkSourceAuto+1; src++ {
		if e := FromIssueLinkSourceModelToEntity(src); e.String() != src.String() {
			t.Errorf("source %v maps to %v", src, e)
		}
	}
	if got := FromIssueStatusEntitiesToModels([]projectentity.IssueStatus{projectentity.IssueStatusOngoing}); len(got) != 1 || got[0] != projectmodel.IssueStatusOngoing {
		t.Errorf("statuses map to %v", got)
	}
	if got := FromIssuePriorityEntitiesToModels([]projectentity.IssuePriority{projectentity.IssuePriorityHigh}); len(got) != 1 || got[0].String() != "high" {
		t.Errorf("priorities map to %v", got)
	}
}

// A task's role is stored by its number and read back by its name.
func TestIssueTaskRolesMapByName(t *testing.T) {
	for _, r := range []projectentity.IssueTaskRole{projectentity.IssueTaskRoleBuild, projectentity.IssueTaskRoleReview, projectentity.IssueTaskRoleFix} {
		if got := FromIssueTaskRoleModelToEntity(FromIssueTaskRoleEntityToModel(r)); got != r {
			t.Errorf("%q read back as %q", r, got)
		}
	}
	if FromIssueTaskRoleEntityToModel("deploy") != projectmodel.IssueTaskRoleBuild {
		t.Error("an unknown role is not stored as a build")
	}
}
