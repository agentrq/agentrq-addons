// Copyright 2026 Contextual, Inc. https://agentrq.com
// This notice may not be modified or removed.
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

package coredb

import (
	"errors"
	"testing"
	"time"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"github.com/agentrq/agentrq-pro/projects/internal/coremodel"
	"github.com/agentrq/agentrq/backend/addon/addontest"
)

var t0 = time.Date(2026, 11, 13, 12, 0, 0, 0, time.UTC)

func openDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open("file:"+t.TempDir()+"/c.db"), &gorm.Config{Logger: logger.Discard})
	if err != nil {
		t.Fatal(err)
	}
	if err := addontest.Migrate(db); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if s, err := db.DB(); err == nil {
			_ = s.Close()
		}
	})
	return db
}

func TestTeamVersionConflict(t *testing.T) {
	if got := (&TeamVersionConflict{Current: 3}).Error(); got != "the team changed: it is at version 3" {
		t.Errorf("team: %q", got)
	}
	if got := (&TeamVersionConflict{Current: 2, Of: "issue"}).Error(); got != "the issue changed: it is at version 2" {
		t.Errorf("issue: %q", got)
	}
}

func TestEscapeLike(t *testing.T) {
	if got := EscapeLike(`a%b_c\d`); got != `a\%b\_c\\d` {
		t.Errorf("EscapeLike = %q", got)
	}
}

func TestRows(t *testing.T) {
	db := openDB(t)
	if err := db.Create(&coremodel.Team{ID: 1, Name: "core", Version: 1, CreatedAt: t0, UpdatedAt: t0}).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&coremodel.TeamMember{ID: 1, TeamID: 1, UserID: 10, CreatedAt: t0, UpdatedAt: t0}).Error; err != nil {
		t.Fatal(err)
	}
	if err := LockTeam(db, 1); err != nil {
		t.Errorf("LockTeam: %v", err)
	}
	if err := LockTeam(db, 2); !errors.Is(err, ErrNotFound) {
		t.Errorf("LockTeam of no team: %v", err)
	}
	if m, err := TeamMember(db, 1, 10); err != nil || m.ID != 1 {
		t.Errorf("TeamMember = %+v, %v", m, err)
	}
	if _, err := TeamMember(db, 1, 11); !errors.Is(err, ErrNotFound) {
		t.Errorf("TeamMember of no member: %v", err)
	}
	if err := RecordTeamActivity(db, coremodel.TeamManagementActivity{ID: 5, TeamID: 1, ActorUserID: 10, Action: "pano.shared", CreatedAt: t0}); err != nil {
		t.Fatal(err)
	}
	a, err := First[coremodel.TeamManagementActivity](db.Where("id = ?", 5))
	if err != nil || a.Details != "{}" {
		t.Errorf("activity = %+v, %v", a, err)
	}
	if err := RecordTeamActivity(db, coremodel.TeamManagementActivity{ID: 6, TeamID: 1, Details: `{"a":"b"}`, CreatedAt: t0}); err != nil {
		t.Fatal(err)
	}
	if a, _ := First[coremodel.TeamManagementActivity](db.Where("id = ?", 6)); a.Details != `{"a":"b"}` {
		t.Errorf("details = %q", a.Details)
	}

	// A failing statement is First's error, and LockTeam's.
	bad := db.Session(&gorm.Session{NewDB: true})
	_ = bad.Callback().Query().Before("gorm:query").Register("fail", func(tx *gorm.DB) { _ = tx.AddError(errors.New("down")) })
	_ = bad.Callback().Raw().Before("gorm:raw").Register("fail", func(tx *gorm.DB) { _ = tx.AddError(errors.New("down")) })
	if _, err := First[coremodel.Team](bad.Where("id = ?", 1)); err == nil || errors.Is(err, ErrNotFound) {
		t.Errorf("First on a failing database: %v", err)
	}
	if err := LockTeam(bad, 1); err == nil || errors.Is(err, ErrNotFound) {
		t.Errorf("LockTeam on a failing database: %v", err)
	}
}
