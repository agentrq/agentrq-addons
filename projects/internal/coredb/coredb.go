// Copyright 2026 Contextual, Inc. https://agentrq.com
// This notice may not be modified or removed.
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

// Package coredb is the few of AgentRQ's own SQL helpers the add-on's
// transactions share with AgentRQ's, copied from its repository, so they
// take the same locks and write the same history: an add-on imports none of
// its internals. Keep each as AgentRQ's of the same name does.
package coredb

import (
	"fmt"
	"strings"

	"gorm.io/gorm"

	"github.com/agentrq/agentrq-pro/projects/internal/coremodel"
	"github.com/agentrq/agentrq/backend/addon"
)

// ErrNotFound is a row that is not there, or one the caller may not see.
var ErrNotFound = addon.ErrNotFound

// TeamVersionConflict is a change made from a version another change has
// replaced: Current is the version now, and Of what changed, a team when
// empty.
type TeamVersionConflict struct {
	Current int64
	Of      string
}

func (e *TeamVersionConflict) Error() string {
	of := e.Of
	if of == "" {
		of = "team"
	}
	return fmt.Sprintf("the %s changed: it is at version %d", of, e.Current)
}

// First reads the one row q finds into a T, or ErrNotFound.
func First[T any](q *gorm.DB) (T, error) {
	var rows []T
	if err := q.Limit(1).Find(&rows).Error; err != nil {
		var zero T
		return zero, err
	}
	if len(rows) == 0 {
		var zero T
		return zero, ErrNotFound
	}
	return rows[0], nil
}

var likeEscaper = strings.NewReplacer(`\`, `\\`, "%", `\%`, "_", `\_`)

// EscapeLike escapes s for a LIKE pattern with ESCAPE '\'.
func EscapeLike(s string) string { return likeEscaper.Replace(s) }

// LockTeam holds the team's row until the transaction ends, without moving
// its version: a cap on the team's projects is counted under it, and a
// share made without a team version. ErrNotFound when the team is gone.
func LockTeam(tx *gorm.DB, teamID int64) error {
	res := tx.Exec("UPDATE teams SET id = id WHERE id = ?", teamID)
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return ErrNotFound
	}
	return nil
}

// TeamMember is the user's membership of the team; ErrNotFound when they
// are not in it.
func TeamMember(tx *gorm.DB, teamID, userID int64) (coremodel.TeamMember, error) {
	return First[coremodel.TeamMember](tx.Where("team_id = ? AND user_id = ?", teamID, userID))
}

// RecordTeamActivity writes the activity of a team's change, in its
// transaction.
func RecordTeamActivity(tx *gorm.DB, act coremodel.TeamManagementActivity) error {
	if act.Details == "" {
		act.Details = "{}"
	}
	return tx.Create(&act).Error
}
