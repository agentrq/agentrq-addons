// Copyright 2026 Contextual, Inc. https://agentrq.com
// This notice may not be modified or removed.
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

package projectrepo

import (
	"context"
	"errors"
	"testing"

	"gorm.io/gorm"

	"github.com/agentrq/agentrq-pro/projects/internal/coredb"
	"github.com/agentrq/agentrq-pro/projects/internal/projectmodel"
)

// meanwhile runs fn in the change's own transaction just before its nth
// read of table: what another change would have committed before a row
// was held. SQLite takes one writer at a time, so this stands in for it.
func meanwhile(t *testing.T, db *gorm.DB, table string, n int, fn func(tx *gorm.DB) error) {
	t.Helper()
	seen := 0
	name := "test:meanwhile-" + table
	err := db.Callback().Query().Before("gorm:query").Register(name, func(tx *gorm.DB) {
		if tx.DryRun || tx.Statement.Table != table {
			return
		}
		if seen++; seen == n {
			if err := fn(tx.Session(&gorm.Session{NewDB: true})); err != nil {
				t.Error(err)
			}
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Callback().Query().Remove(name) })
}

// A change that finds the issue's rows changed once it holds them refuses,
// or reads it gone.
func TestIssueChangedMeanwhile(t *testing.T) {
	ctx := context.Background()
	t.Run("deleted before its row is held", func(t *testing.T) {
		g := freshIssueRig(t)
		iss := g.issue(t, g.p.ID, "Gone", nil)
		meanwhile(t, g.db, "addon_projects_issues", 3, func(tx *gorm.DB) error {
			return tx.Exec("DELETE FROM addon_projects_issues WHERE id = ?", iss.ID).Error
		})
		if err := g.r.DeleteIssue(ctx, issueChange(iss.ID, iss.Version)); !errors.Is(err, coredb.ErrNotFound) {
			t.Errorf("got %v, want ErrNotFound", err)
		}
	})
	t.Run("a sub-issue added before its row is held", func(t *testing.T) {
		g := freshIssueRig(t)
		iss := g.issue(t, g.p.ID, "Parent", nil)
		meanwhile(t, g.db, "addon_projects_issues", 3, func(tx *gorm.DB) error {
			return tx.Create(&projectmodel.Issue{ID: testIDs(), TeamID: 1, ProjectID: g.p.ID, ParentID: iss.ID, Number: 99, Title: "Late", TitleKey: "late", Version: 1}).Error
		})
		var conflict *coredb.TeamVersionConflict
		if err := g.r.DeleteIssue(ctx, issueChange(iss.ID, iss.Version)); !errors.As(err, &conflict) {
			t.Errorf("got %v, want a conflict", err)
		}
	})
	t.Run("moved to another project before work on it", func(t *testing.T) {
		g := freshIssueRig(t)
		iss := g.issue(t, g.p.ID, "Moving", nil)
		other := projectmodel.Project{ID: testIDs(), TeamID: 1, Name: "Other", NameKey: "other", Status: projectmodel.ProjectStatusOngoing, Version: 1}
		if err := g.db.Create(&other).Error; err != nil {
			t.Fatal(err)
		}
		meanwhile(t, g.db, "addon_projects_issues", 2, func(tx *gorm.DB) error {
			return tx.Exec("UPDATE addon_projects_issues SET project_id = ? WHERE id = ?", other.ID, iss.ID).Error
		})
		var conflict *coredb.TeamVersionConflict
		if _, err := g.workOn(ctx, iss.ID, pjBackend, pjAlice); !errors.As(err, &conflict) {
			t.Errorf("got %v, want a conflict", err)
		}
	})
}

// A member leaving who still works an issue they are not assigned is taken
// off it as its worker, and nothing is written to its history.
func TestIssueWorkerLeaving(t *testing.T) {
	g := freshIssueRig(t)
	iss := g.issue(t, g.p.ID, "Theirs", func(i *projectmodel.Issue) { i.WorkerUserID = pjBob; i.AssigneeUserID = pjAlice })
	before := len(g.history(iss.ID))
	if err := g.db.Transaction(func(tx *gorm.DB) error { return dropMemberProjects(tx, 1, pjBob, pjBob, teamT0) }); err != nil {
		t.Fatal(err)
	}
	if now, n := g.now(t, iss.ID), len(g.history(iss.ID)); now.WorkerUserID != 0 || now.AssigneeUserID != pjAlice || n != before {
		t.Errorf("after Bob left: %+v, %d history rows, want %d", now, n, before)
	}
}
