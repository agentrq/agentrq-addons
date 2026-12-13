// Copyright 2026 Contextual, Inc. https://agentrq.com
// This notice may not be modified or removed.
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

// Package coremodel is the rows of AgentRQ's own tables the add-on reads
// and writes, each the columns it names: an add-on imports none of AgentRQ's
// internals. They are never migrated here, nor listed in the add-on's
// Models, which AgentRQ would refuse; the tests migrate AgentRQ's real
// schema (addontest.Migrate) and check each column, so a change there that
// these do not follow fails a test.
package coremodel

import (
	"time"

	"github.com/agentrq/agentrq/backend/addon"
)

type (
	// User is an account.
	User struct {
		ID        int64 `gorm:"primaryKey;autoIncrement:false"`
		CreatedAt time.Time
		UpdatedAt time.Time
		Email     string
		Name      string
		Picture   string
	}

	// Workspace is an account's workspace; ForkOfID is its parent, for a
	// fork.
	Workspace struct {
		ID         int64 `gorm:"primaryKey;autoIncrement:false"`
		CreatedAt  time.Time
		UpdatedAt  time.Time
		UserID     int64
		Name       string
		ArchivedAt *time.Time
		ForkOfID   int64
	}

	// Task is a task in a workspace.
	Task struct {
		ID                   int64 `gorm:"primaryKey;autoIncrement:false"`
		CreatedAt            time.Time
		UpdatedAt            time.Time
		UserID               int64
		WorkspaceID          int64
		CreatedBy            string
		Assignee             string
		Status               string
		Title                string
		Body                 string
		CronSchedule         string
		ParentID             int64
		TriggerID            int64
		CreatedByWorkspaceID int64
		AgentID              int64
		AgentModelID         int64
	}

	// Team is a team, whose version every change of its own moves on.
	Team struct {
		ID        int64 `gorm:"primaryKey;autoIncrement:false"`
		CreatedAt time.Time
		UpdatedAt time.Time
		Name      string
		Version   int64
	}

	// TeamMember is an account in a team.
	TeamMember struct {
		ID        int64 `gorm:"primaryKey;autoIncrement:false"`
		CreatedAt time.Time
		UpdatedAt time.Time
		TeamID    int64
		UserID    int64
	}

	// WorkspaceShare is a workspace shared with a team, in one of its team
	// workspaces.
	WorkspaceShare struct {
		ID              int64 `gorm:"primaryKey;autoIncrement:false"`
		CreatedAt       time.Time
		UpdatedAt       time.Time
		TeamID          int64
		WorkspaceID     int64
		UserID          int64
		HideTasks       bool
		HideSkills      bool
		HideMemory      bool
		TeamWorkspaceID int64
	}

	// TeamWorkspace is the workspaces of one name in a team.
	TeamWorkspace struct {
		ID        int64 `gorm:"primaryKey;autoIncrement:false"`
		CreatedAt time.Time
		UpdatedAt time.Time
		TeamID    int64
		Name      string
		NameKey   string
		Version   int64
	}

	// PanoDoc is an account's Pano doc, gone once ExpiresAt is past.
	PanoDoc struct {
		ID        int64 `gorm:"primaryKey;autoIncrement:false"`
		CreatedAt time.Time
		UpdatedAt time.Time
		UserID    int64
		Title     string
		ExpiresAt time.Time
		Version   int64
	}

	// PanoDocShare is a Pano doc shared with a team.
	PanoDocShare struct {
		ID        int64 `gorm:"primaryKey;autoIncrement:false"`
		CreatedAt time.Time
		TeamID    int64
		DocID     int64
		UserID    int64
	}

	// TeamManagementActivity is a row of a team's activity log.
	TeamManagementActivity struct {
		ID                int64 `gorm:"primaryKey;autoIncrement:false"`
		TeamID            int64
		ActorUserID       int64
		Action            string
		TargetUserID      *int64
		TargetEmail       *string
		TargetWorkspaceID *int64
		Details           string
		CreatedAt         time.Time
	}

	// EventTrigger makes a task in a workspace, or an add-on's work in its
	// target, when its event fires. TargetKind is "" for a workspace's.
	EventTrigger struct {
		ID          int64 `gorm:"primaryKey;autoIncrement:false"`
		CreatedAt   time.Time
		UpdatedAt   time.Time
		EventID     int64
		WorkspaceID int64
		UserID      int64
		Title       string
		Body        string
		TargetKind  string
		TargetID    int64
	}

	// TaskStateTransition is a task's move from one state to another, and
	// AgentID the agent that made it, 0 for none.
	TaskStateTransition struct {
		ID      int64 `gorm:"primaryKey"`
		TaskID  int64
		AgentID int64
	}

	// Agent and AgentModel name an agent and a model, by their names'
	// hashes.
	Agent struct {
		ID        int64 `gorm:"primaryKey;autoIncrement:false"`
		Name      string
		CreatedAt time.Time
	}
	AgentModel struct {
		ID        int64 `gorm:"primaryKey;autoIncrement:false"`
		Name      string
		CreatedAt time.Time
	}
)

func (User) TableName() string                   { return "users" }
func (Workspace) TableName() string              { return "workspaces" }
func (Task) TableName() string                   { return "tasks" }
func (Team) TableName() string                   { return "teams" }
func (TeamMember) TableName() string             { return "team_members" }
func (WorkspaceShare) TableName() string         { return "workspace_shares" }
func (TeamWorkspace) TableName() string          { return "team_workspaces" }
func (PanoDoc) TableName() string                { return "pano_docs" }
func (PanoDocShare) TableName() string           { return "pano_doc_shares" }
func (TeamManagementActivity) TableName() string { return "team_management_activities" }
func (EventTrigger) TableName() string           { return addon.TriggersTable }
func (TaskStateTransition) TableName() string    { return "task_state_transitions" }
func (Agent) TableName() string                  { return "agents" }
func (AgentModel) TableName() string             { return "agent_models" }

// All are the rows, for a test that checks them against AgentRQ's schema.
func All() []any {
	return []any{&User{}, &Workspace{}, &Task{}, &Team{}, &TeamMember{}, &WorkspaceShare{}, &TeamWorkspace{},
		&PanoDoc{}, &PanoDocShare{}, &TeamManagementActivity{}, &EventTrigger{}, &TaskStateTransition{}, &Agent{}, &AgentModel{}}
}

// A team activity's actions the add-on records, as AgentRQ names them.
const (
	TeamActivityPanoShared = "pano.shared"
)

// TriggerKind is the add-on's trigger target kind, a trigger's target_kind.
const TriggerKind = "project"
