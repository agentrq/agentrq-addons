// Copyright 2026 Contextual, Inc. https://agentrq.com
// This notice may not be modified or removed.
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

package projectview

import "time"

// TeamOwner is a member as a team shows them, as AgentRQ's own views do.
type TeamOwner struct {
	UserID  string `json:"userId"`
	Name    string `json:"name"`
	Picture string `json:"picture"`
}

// TeamWorkspace is a workspace a team reads, as AgentRQ's team views show
// it: sharedName is the name it is shared under, its own or its parent's.
type TeamWorkspace struct {
	ID              string    `json:"id"`
	Name            string    `json:"name"`
	SharedName      string    `json:"sharedName"`
	Owner           TeamOwner `json:"owner"`
	ForkOfID        string    `json:"forkOfId,omitempty"`
	TeamWorkspaceID string    `json:"teamWorkspaceId,omitempty"`
}

// TeamTask is a task as a team sees it: AgentRQ's team task's fields that a
// new task has, with whose it is and the team workspace it is in.
type TeamTask struct {
	ID          string    `json:"id"`
	WorkspaceID string    `json:"workspaceId"`
	Title       string    `json:"title"`
	Status      string    `json:"status"`
	Assignee    string    `json:"assignee"`
	CreatedAt   time.Time `json:"createdAt"`
	UpdatedAt   time.Time `json:"updatedAt"`
	Owner       TeamOwner `json:"owner"`
	SharedName  string    `json:"sharedName"`
}

// IssueKeyResponse is a team's issue key, "" until a member sets it.
type IssueKeyResponse struct {
	IssueKey string `json:"issueKey"`
}

// SetIssueKeyRequest sets a team's issue key: 3 capital letters, set once.
type SetIssueKeyRequest struct {
	IssueKey string `json:"issueKey"`
}
