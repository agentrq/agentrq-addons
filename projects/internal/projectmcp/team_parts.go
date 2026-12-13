// Copyright 2026 Contextual, Inc. https://agentrq.com
// This notice may not be modified or removed.
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

// Package projectmcp is the project and issue tools of the account's
// supervisor server.
package projectmcp

import (
	"context"
	_ "embed"
	"errors"
	"fmt"
	"strings"

	"github.com/mustafaturan/monoflake"

	"github.com/agentrq/agentrq-pro/projects/internal/projectentity"
	"github.com/agentrq/agentrq-pro/projects/internal/projectrepo"
	"github.com/agentrq/agentrq-pro/projects/internal/teamtools"
	"github.com/agentrq/agentrq/backend/addon"
)

// The supervisor reaches every project of the person's teams, as the pages
// do: the project and issue controllers check membership on every call, so
// the tools here only work out which team a call means. AgentRQ counts each
// call and sets its context as the change of the agent calling.

// ProjectTools are the project controller's methods the project tool runs.
type ProjectTools interface {
	SearchProjects(ctx context.Context, req projectentity.SearchProjectsRequest) (projectentity.ProjectPage, error)
	GetProject(ctx context.Context, ref projectentity.ProjectRef) (projectentity.ProjectDetail, error)
	CreateProject(ctx context.Context, req projectentity.CreateProjectRequest) (projectentity.ProjectDetail, error)
	UpdateProject(ctx context.Context, req projectentity.UpdateProjectRequest) (projectentity.Project, error)
	CreateMilestone(ctx context.Context, ref projectentity.ProjectRef, f projectentity.MilestoneFields) (projectentity.ProjectMilestone, error)
	UpdateMilestone(ctx context.Context, ref projectentity.ProjectRef, f projectentity.MilestoneFields) (projectentity.ProjectMilestone, error)
	AddLink(ctx context.Context, req projectentity.AddProjectLinkRequest) (projectentity.ProjectLink, error)
	RemoveLink(ctx context.Context, ref projectentity.ProjectRef) error
}

// IssueTools are the issue controller's methods the issue tool runs.
type IssueTools interface {
	SearchIssues(ctx context.Context, req projectentity.SearchIssuesRequest) (projectentity.IssuePage, error)
	GetIssue(ctx context.Context, ref projectentity.IssueRef) (projectentity.IssueDetail, error)
	CreateIssue(ctx context.Context, req projectentity.CreateIssueRequest) (projectentity.IssueDetail, error)
	UpdateIssue(ctx context.Context, req projectentity.UpdateIssueRequest) (projectentity.Issue, error)
	WorkOnIssue(ctx context.Context, req projectentity.WorkOnIssueRequest) (projectentity.WorkOnIssueResponse, error)
	ListHistory(ctx context.Context, ref projectentity.IssueRef) (projectentity.IssueActivityPage, error)
	AddLink(ctx context.Context, req projectentity.AddIssueLinkRequest) (projectentity.IssueLink, error)
	RemoveLink(ctx context.Context, ref projectentity.IssueRef) error
	AddBlocker(ctx context.Context, req projectentity.IssueBlockerRequest) (projectentity.IssueDetail, error)
	RemoveBlocker(ctx context.Context, req projectentity.IssueBlockerRequest) (projectentity.IssueDetail, error)
}

// TeamLister lists the teams an account is in, with their issue keys.
type TeamLister interface {
	ListUserTeams(ctx context.Context, userID int64) ([]projectrepo.TeamRow, error)
}

// Parts are what the tools run on: the project and issue controllers, and
// the account's teams.
type Parts struct {
	Projects ProjectTools
	Issues   IssueTools
	Teams    TeamLister
}

// supervisorTools are the project and issue tools of the account's server.
type supervisorTools struct {
	projects ProjectTools
	issues   IssueTools
	teams    TeamLister
}

// twoInputs is how every action tool's description tells of its inputs, as
// AgentRQ's own tools tell it.
const twoInputs = "Two inputs: action, one of the enum, and payload, an object with that action's fields; leave payload out when the action takes none. " +
	"Run action help for every action, or help with payload {\"topic\": \"<action>\"} for one action's fields and an example. "

// Instructions is the supervisor's line on the tools.
const Instructions = "- `project`, `issue`: the person's teams' projects and issues; `issue` workOn starts a task on one.\n"

var (
	//go:embed references/project.md
	projectReference string
	//go:embed references/issue.md
	issueReference string
)

// Tools are the project and issue tools on p, for the account's server.
func Tools(p Parts) []addon.Tool {
	s := &supervisorTools{projects: p.Projects, issues: p.Issues, teams: p.Teams}
	return []addon.Tool{
		{Name: "project", Summary: "A team's projects, their milestones and links.", Description: projectToolDescription,
			Title: "Manage a team's projects", Overwrites: true, Actions: s.projectActions(),
			Setup: "Plan a team's projects, their milestones and links.", Reference: projectReference},
		{Name: "issue", Summary: "A team's issues, and starting work on one.", Description: issueToolDescription,
			Title: "Manage a team's issues", Overwrites: true, Actions: s.issueActions(),
			Setup: "File, find and start work on a team's issues.", Reference: issueReference},
	}
}

// action is a with the details help adds below its summary, and the
// payload it prints as a call.
func action(a addon.ToolAction, details, example string) addon.ToolAction {
	a.Details, a.Example = details, example
	return a
}

// reads marks an action that changes nothing.
func reads(a addon.ToolAction) addon.ToolAction {
	a.Reads = true
	return a
}

// answer is a tool's answer: the text, or the refusal as an agent is told it.
func answer(b []byte, err error) (string, error) {
	if err != nil {
		return "", teamtools.Err(err)
	}
	return string(b), nil
}

// teamID is the team a call works in: the one it names, else the account's
// only team. An account in more than one team must name one, and is told
// which it has.
func (s *supervisorTools) teamID(ctx context.Context, userID int64, named string) (int64, error) {
	if named != "" {
		id := monoflake.IDFromBase62(named).Int64()
		if id <= 0 {
			return 0, fmt.Errorf("teamId %q is not an id", named)
		}
		return id, nil
	}
	teams, err := s.teams.ListUserTeams(ctx, userID)
	if err != nil {
		return 0, err
	}
	switch len(teams) {
	case 0:
		return 0, errors.New("this account is in no team: projects and issues belong to a team, which a person creates on the Teams page")
	case 1:
		return teams[0].ID, nil
	}
	return 0, fmt.Errorf("this account is in %d teams: send teamId, one of %s", len(teams), teamNames(teams))
}

// teamNames names teams for a refusal: each name with its id.
func teamNames(teams []projectrepo.TeamRow) string {
	names := make([]string, len(teams))
	for i, t := range teams {
		names[i] = fmt.Sprintf("%s (%s)", t.Name, monoflake.ID(t.ID).String())
	}
	return strings.Join(names, ", ")
}

// keyTeam is the one team of the account's whose issue key is key, for an
// identifier sent without a team. Two teams can use one key: then the call
// is refused, naming both, so that the caller says which.
func (s *supervisorTools) keyTeam(ctx context.Context, userID int64, key string) (int64, error) {
	teams, err := s.teams.ListUserTeams(ctx, userID)
	if err != nil {
		return 0, err
	}
	var with []projectrepo.TeamRow
	for _, t := range teams {
		if t.IssueKey == key {
			with = append(with, t)
		}
	}
	switch len(with) {
	case 0:
		return 0, projectentity.ErrNotFound
	case 1:
		return with[0].ID, nil
	}
	return 0, fmt.Errorf("the key %s is used by more than one of this account's teams, %s: send teamId with it, or the issue's id", key, teamNames(with))
}

// keyHint adds to a refusal to create a team's project what its first one
// needs while the team has no issue key. Any other refusal is answered as
// it is.
func (s *supervisorTools) keyHint(ctx context.Context, userID, teamID int64, err error) error {
	teams, lerr := s.teams.ListUserTeams(ctx, userID)
	if lerr != nil {
		return err
	}
	for _, t := range teams {
		if t.ID == teamID && t.IssueKey == "" {
			return fmt.Errorf("%w. The team has no issue key yet: send issueKey, 3 capital letters set once for good", err)
		}
	}
	return err
}

// issueRef is the issue a call names, by its id or its identifier (ENG-42),
// in the team it names, or for an identifier the team using its key.
func (s *supervisorTools) issueRef(ctx context.Context, userID int64, teamID, issue string) (projectentity.IssueRef, error) {
	ref, err := teamtools.IssueRef(issue, userID)
	if err != nil {
		return projectentity.IssueRef{}, err
	}
	if ref.Key != "" && teamID == "" {
		ref.TeamID, err = s.keyTeam(ctx, userID, ref.Key)
	} else {
		ref.TeamID, err = s.teamID(ctx, userID, teamID)
	}
	return *ref, err
}

// issueID is the issue a write names, as its id: an identifier is read
// first, since a write names the row it changes.
func (s *supervisorTools) issueID(ctx context.Context, userID int64, teamID, issue string) (projectentity.IssueRef, error) {
	ref, err := s.issueRef(ctx, userID, teamID, issue)
	if err != nil || ref.IssueID != 0 {
		return ref, err
	}
	d, err := s.issues.GetIssue(ctx, ref)
	if err != nil {
		return projectentity.IssueRef{}, err
	}
	return projectentity.IssueRef{UserID: userID, TeamID: ref.TeamID, IssueID: d.Issue.ID}, nil
}
