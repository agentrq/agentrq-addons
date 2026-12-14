// Copyright 2026 Contextual, Inc. https://agentrq.com
// This notice may not be modified or removed.
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

// Package workspacetools is the project and issue tools of a workspace's
// MCP server.
package workspacetools

import (
	"context"
	_ "embed"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/mustafaturan/monoflake"

	"github.com/agentrq/agentrq-pro/projects/internal/projectentity"
	"github.com/agentrq/agentrq-pro/projects/internal/projectmapper"
	"github.com/agentrq/agentrq-pro/projects/internal/projectrepo"
	"github.com/agentrq/agentrq-pro/projects/internal/teamtools"
	"github.com/agentrq/agentrq/backend/addon"
)

// The project and issue tools: a workspace's agent works on the projects the
// workspace is on (its parent's, for a fork), and their issues, as the
// workspace's owner, through the controllers the pages use. Every call reads
// which projects those are again, from the mapping rows and whether the team
// may still read the workspace's tasks: any other project, or its issue, is
// not found, as for someone outside the team. There are no deletes, and no
// archiving.

// TeamProjects are the project controller's methods the project tool runs.
type TeamProjects interface {
	GetProject(ctx context.Context, ref projectentity.ProjectRef) (projectentity.ProjectDetail, error)
	CreateProject(ctx context.Context, req projectentity.CreateProjectRequest) (projectentity.ProjectDetail, error)
	UpdateProject(ctx context.Context, req projectentity.UpdateProjectRequest) (projectentity.Project, error)
	CreateMilestone(ctx context.Context, ref projectentity.ProjectRef, f projectentity.MilestoneFields) (projectentity.ProjectMilestone, error)
	UpdateMilestone(ctx context.Context, ref projectentity.ProjectRef, f projectentity.MilestoneFields) (projectentity.ProjectMilestone, error)
	WorkspaceProjects(ctx context.Context, userID, workspaceID int64, milestones bool) ([]projectentity.WorkspaceProject, error)
}

// TeamIssues are the issue controller's methods the issue tool runs.
type TeamIssues interface {
	SearchIssues(ctx context.Context, req projectentity.SearchIssuesRequest) (projectentity.IssuePage, error)
	GetIssue(ctx context.Context, ref projectentity.IssueRef) (projectentity.IssueDetail, error)
	CreateIssue(ctx context.Context, req projectentity.CreateIssueRequest) (projectentity.IssueDetail, error)
	UpdateIssue(ctx context.Context, req projectentity.UpdateIssueRequest) (projectentity.Issue, error)
}

// TeamShares lists the teams an owner's workspace is shared with and the
// teams the owner is in, and names the issue a task works on, 0 for none.
type TeamShares interface {
	ListWorkspaceShares(ctx context.Context, userID, workspaceID int64) ([]projectrepo.ShareRow, error)
	ListUserTeams(ctx context.Context, userID int64) ([]projectrepo.TeamRow, error)
	TaskIssue(ctx context.Context, taskID int64) (int64, error)
}

// TeamParts are what the project and issue tools run on.
type TeamParts struct {
	Projects TeamProjects
	Issues   TeamIssues
	Shares   TeamShares
}

// workspaceTools are the project and issue tools of the workspace a call
// is made on.
type workspaceTools struct {
	teamParts TeamParts
}

//go:embed references/project.md
var projectReference string

//go:embed references/issue.md
var issueReference string

// Tools are the project and issue tools on p.
func Tools(p TeamParts) []addon.Tool {
	ps := &workspaceTools{teamParts: p}
	return []addon.Tool{
		{Name: "project", Summary: "The team projects this workspace works on, and their milestones.", Description: ProjectToolDescription,
			Title: "This workspace's team projects", Actions: ps.projectActions(), Reference: projectReference},
		{Name: "issue", Summary: "The issues of this workspace's projects.", Description: IssueToolDescription,
			Title: "Issues of this workspace's projects", Actions: ps.issueActions(), Reference: issueReference},
	}
}

// Get is what workspace get adds: the workspace's team projects.
func Get(p TeamParts) addon.WorkspaceGet {
	ps := &workspaceTools{teamParts: p}
	return addon.WorkspaceGet{Summary: "and its team projects", Text: ps.workspaceProjects}
}

type (
	WorkspaceGetProjectParams struct {
		teamtools.OneProject
	}
	WorkspaceCreateProjectParams struct {
		TeamID string `json:"teamId,omitempty" jsonschema:"The team, needed only when this workspace is shared with more than one"`
		teamtools.NewProject
		teamtools.FirstProjectKey
	}
	WorkspaceUpdateProjectParams struct {
		teamtools.ProjectEdit
		Status *string `json:"status,omitempty" jsonschema:"backlog, notstarted, ongoing, blocked, completed or rejected; archiving is left to people"`
		teamtools.ProjectPlanEdit
	}
	WorkspaceAddMilestoneParams struct {
		teamtools.NewMilestone
	}
	WorkspaceUpdateMilestoneParams struct {
		teamtools.MilestoneEdit
	}
	WorkspaceSearchIssuesParams struct {
		teamtools.IssueFilter
	}
	WorkspaceGetIssueParams struct {
		teamtools.OneIssue
	}
	WorkspaceCreateIssueParams struct {
		ProjectID string `json:"projectId,omitempty" jsonschema:"The project it is in; left out, the project of the issue your task is on, else this workspace's only project"`
		teamtools.NewIssue
	}
	WorkspaceUpdateIssueParams struct {
		teamtools.IssueEdit
		teamtools.IssuePlanEdit
	}
)

const (
	ProjectToolDescription = "The team projects this workspace works on, listed by workspace get, and their milestones. Two inputs: action, and payload, the action's fields; help gives an action's payload and an example. " +
		"get {projectId}: a project with its milestones, links, workspaces and version. " +
		"create {name}: a project in a team this workspace is shared with (teamId when more than one), with this workspace on it; at most 10 a minute; a team without an issue key needs issueKey first. " +
		"update {projectId, version}: changes only the fields sent; archiving, and changing an archived project, are left to people. " +
		"addMilestone {projectId, name}, updateMilestone {projectId, milestoneId, version}. " +
		"Any other project is not found. Nothing is deleted here. " +
		"Create a project or a milestone only when your task asks for one."
	IssueToolDescription = "The issues of this workspace's projects, named by id or identifier like ENG-42. Two inputs: action, and payload, the action's fields; help gives an action's payload and an example. " +
		"search {q, projectId, status, assignee, workedBy, parentId, blocked}: issues of projects that are not archived. " +
		"get {issueId}: an issue with its sub-issues, the tasks that worked on it, links, blockedBy, blocks and version. " +
		"create {title}: in projectId, else the project of the issue your task is on, else this workspace's only project; parentId makes a sub-issue; at most 10 a minute. " +
		"update {issueId, version}: changes only the fields sent; status is refused while a task is open on it, since it follows that task. " +
		"An issue of any other project is not found. Nothing is deleted here. " +
		"Work on an issue happens through the task on it: report there, and its status follows the task. " +
		"create is for a finding outside your task: search for it first, and file one issue per finding."
)

func (ps *workspaceTools) projectActions() []addon.ToolAction {
	return []addon.ToolAction{
		withAction(addon.NewToolAction("get", "Get a project with its description, milestones, links, workspaces and version.", ps.handleGetProject), "Only the projects workspace get lists; any other is not found.", `{"projectId": "0nCjb0R908y"}`, true),
		withAction(addon.NewToolAction("create", "Create a project in a team this workspace is shared with, and put this workspace on it.", ps.handleCreateProject), "Only when your task asks for a project. The team is the one this workspace is shared with with its tasks visible; send teamId when there is more than one. The lead is the workspace's owner unless leadUserId names another member. Limited to 10 a minute per account, as on the page. A team needs its issue key, 3 capital letters set once, before its first project: send issueKey when the refusal asks for it.", `{"name": "Launch", "summary": "Ship the public beta", "status": "notstarted", "targetDate": "2027-02-01"}`, false),
		withAction(addon.NewToolAction("update", "Update a project: only the fields sent change.", ps.handleUpdateProject), "Send the version you read; a change made since is refused with the version now, and you read it again. A project is archived, changed while archived, or brought back only by people, on its page.", `{"projectId": "0nCjb0R908y", "version": 2, "status": "ongoing"}`, false),
		withAction(addon.NewToolAction("addMilestone", "Add a milestone to a project.", ps.handleAddMilestone), "Only when your task asks for a milestone.", `{"projectId": "0nCjb0R908y", "name": "Beta", "targetDate": "2027-01-20"}`, false),
		withAction(addon.NewToolAction("updateMilestone", "Update a milestone: only the fields sent change.", ps.handleUpdateMilestone), "", `{"projectId": "0nCjb0R908y", "milestoneId": "0nCmX7TfquC", "version": 1, "name": "Beta 1"}`, false),
	}
}

func (ps *workspaceTools) issueActions() []addon.ToolAction {
	return []addon.ToolAction{
		withAction(addon.NewToolAction("search", "Find issues of this workspace's projects by title words or identifier, and filters.", ps.handleSearchIssues), "Issues of archived projects are never listed; get still reads one. Without projectId it searches every project of the workspace in one team: send projectId when they are in more than one. Rows leave the description out. blockedByOpen counts the open issues (backlog, notstarted, ongoing or blocked) each is blocked by, and openBlockers gives the identifiers of the first three; blocked: true keeps only those with one, false those with none.", `{"q": "login", "status": "backlog,notstarted", "assignee": "unassigned"}`, true),
		withAction(addon.NewToolAction("get", "Get an issue with its parent, sub-issues, the tasks that worked on it and their roles, its links, and the issues it is blocked by and blocks.", ps.handleGetIssue), "", `{"issueId": "ENG-42"}`, true),
		withAction(addon.NewToolAction("create", "File an issue in one of this workspace's projects; with parentId, a sub-issue.", ps.handleCreateIssue), "For a finding outside your task: search for it first, and file one issue per finding. Without projectId it goes in the project of the issue your task is on, else in the workspace's only project. Limited to 10 a minute per account, as on the page. Sub-issues are one level deep, in their parent's project.", `{"title": "Fix the login redirect", "priority": "high", "parentId": "0nDT2iTEWWq"}`, false),
		withAction(addon.NewToolAction("update", "Update an issue: only the fields sent change.", ps.handleUpdateIssue), "Send the version you read; it is also refused when its sub-issues changed meanwhile: read it again and retry. The assignee is a team member. The status is set by hand only while no task is open on the issue; while one is, your own included, it follows that task. An issue stays in its project.", `{"issueId": "ENG-42", "version": 3, "assigneeUserId": "0ZzhYQG2qtl"}`, false),
	}
}

// withAction is a with its help: details, an example payload, and whether
// it only reads.
func withAction(a addon.ToolAction, details, example string, reads bool) addon.ToolAction {
	a.Details, a.Example, a.Reads = details, example, reads
	return a
}

var (
	// errNoProjects is a workspace on no project and shared with no team.
	errNoProjects = errors.New("this workspace is on no project and shared with no team: share it with a team, with its tasks visible, from its settings; then create a project here, or add it from a project's page")
	// errNoProject is a workspace on no project yet.
	errNoProject = errors.New("this workspace is on no project: create one with project create, or ask for it to be added from a project's page")
	errArchiving = errors.New("archiving a project is left to people, on its page, as deleting is: set another status")
	// errArchived is a change to an archived project, which would bring
	// it back or work on it under the people who put it away.
	errArchived = errors.New("this project is archived: changing it, or bringing it back, is left to people, on its page")
)

// answer is a call's answer: body as text, or the refusal as the agent is
// told it.
func answer(body []byte, err error) (string, error) {
	if err != nil {
		return "", teamtools.Err(err)
	}
	return string(body), nil
}

// reach is the projects this workspace works on now, archived ones
// included; none at all is told how to get one.
func (ps *workspaceTools) reach(ctx context.Context, call addon.ToolCall) ([]projectentity.WorkspaceProject, error) {
	return ps.teamParts.Projects.WorkspaceProjects(ctx, call.UserID, call.WorkspaceID, false)
}

// noProject is the refusal for a workspace that reaches no project: how to
// get one, depending on whether it is shared with a team at all.
func (ps *workspaceTools) noProject(ctx context.Context, call addon.ToolCall) error {
	shares, err := ps.taskShares(ctx, call)
	if err != nil {
		return err
	}
	if len(shares) == 0 {
		return errNoProjects
	}
	return errNoProject
}

// notReached is the answer for a project or an issue asked for by id when
// the workspace reaches none: not found, and how to get one.
func (ps *workspaceTools) notReached(ctx context.Context, call addon.ToolCall) error {
	hint := ps.noProject(ctx, call)
	if hint == errNoProjects || hint == errNoProject {
		return fmt.Errorf("%w: %w", projectentity.ErrNotFound, hint)
	}
	return hint
}

// taskShares are the teams this workspace is shared with, its tasks visible.
func (ps *workspaceTools) taskShares(ctx context.Context, call addon.ToolCall) ([]projectrepo.ShareRow, error) {
	shares, err := ps.teamParts.Shares.ListWorkspaceShares(ctx, call.UserID, call.ContentID)
	return slices.DeleteFunc(shares, func(s projectrepo.ShareRow) bool { return s.HideTasks }), err
}

// project is one of the projects this workspace works on, by its id, and
// the ref a call on it takes; any other is not found.
func (ps *workspaceTools) project(ctx context.Context, call addon.ToolCall, projectID string) (projectentity.ProjectRef, error) {
	ref, _, err := ps.projectOf(ctx, call, projectID)
	return ref, err
}

// openProject is project for a write: an archived project is refused.
func (ps *workspaceTools) openProject(ctx context.Context, call addon.ToolCall, projectID string) (projectentity.ProjectRef, error) {
	ref, p, err := ps.projectOf(ctx, call, projectID)
	if err == nil && p.Status == projectentity.ProjectStatusArchived {
		err = errArchived
	}
	return ref, err
}

// projectOf is project, with the project as the workspace's list has it.
func (ps *workspaceTools) projectOf(ctx context.Context, call addon.ToolCall, projectID string) (projectentity.ProjectRef, projectentity.Project, error) {
	if _, err := teamtools.PartID("projectId", projectID); err != nil {
		return projectentity.ProjectRef{}, projectentity.Project{}, err
	}
	projects, err := ps.reach(ctx, call)
	if err != nil {
		return projectentity.ProjectRef{}, projectentity.Project{}, err
	}
	return ps.projectIn(ctx, call, projects, projectID)
}

// projectIn is the project of projects, as reach read them, by its id, and
// the ref a call on it takes; any other is not found. Looking it up in the
// list already read, rather than reading again, keeps one call's answer to
// one list.
func (ps *workspaceTools) projectIn(ctx context.Context, call addon.ToolCall, projects []projectentity.WorkspaceProject, projectID string) (projectentity.ProjectRef, projectentity.Project, error) {
	id, err := teamtools.PartID("projectId", projectID)
	if err != nil {
		return projectentity.ProjectRef{}, projectentity.Project{}, err
	}
	for _, p := range projects {
		if p.Project.ID == id {
			return projectentity.ProjectRef{UserID: call.UserID, TeamID: p.Project.TeamID, ProjectID: id}, p.Project, nil
		}
	}
	if len(projects) == 0 {
		return projectentity.ProjectRef{}, projectentity.Project{}, ps.notReached(ctx, call)
	}
	return projectentity.ProjectRef{}, projectentity.Project{}, projectentity.ErrNotFound
}

func (ps *workspaceTools) handleGetProject(ctx context.Context, call addon.ToolCall, args WorkspaceGetProjectParams) (string, error) {
	ref, err := ps.project(ctx, call, args.ProjectID)
	if err != nil {
		return answer(nil, err)
	}
	d, err := ps.teamParts.Projects.GetProject(ctx, ref)
	return answer(projectmapper.FromProjectDetailEntityToHTTPResponse(d), err)
}

// createTeam is the team a project is created in: one this workspace is
// shared with, its tasks visible, which teamId names when there is more
// than one.
func (ps *workspaceTools) createTeam(ctx context.Context, call addon.ToolCall, named string) (int64, error) {
	shares, err := ps.taskShares(ctx, call)
	if err != nil {
		return 0, err
	}
	if named != "" {
		id, err := teamtools.PartID("teamId", named)
		if err != nil {
			return 0, err
		}
		for _, s := range shares {
			if s.TeamID == id {
				return id, nil
			}
		}
		return 0, projectentity.ErrNotFound
	}
	switch len(shares) {
	case 0:
		return 0, errors.New("this workspace is shared with no team with its tasks visible: share it from its settings first")
	case 1:
		return shares[0].TeamID, nil
	}
	names := make([]string, len(shares))
	for i, s := range shares {
		names[i] = fmt.Sprintf("%s (%s)", s.TeamName, monoflake.ID(s.TeamID).String())
	}
	return 0, fmt.Errorf("this workspace is shared with %d teams: send teamId, one of %s", len(shares), strings.Join(names, ", "))
}

func (ps *workspaceTools) handleCreateProject(ctx context.Context, call addon.ToolCall, args WorkspaceCreateProjectParams) (string, error) {
	if args.Status != nil && projectentity.ParseProjectStatus(*args.Status) == projectentity.ProjectStatusArchived {
		return answer(nil, errArchiving)
	}
	f := args.NewProject.Fields()
	if f == nil {
		return answer(nil, teamtools.ErrLeadID)
	}
	teamID, err := ps.createTeam(ctx, call, args.TeamID)
	if err != nil {
		return answer(nil, err)
	}
	if f.LeadUserID == nil {
		owner := call.UserID
		f.LeadUserID = &owner
	}
	d, err := ps.teamParts.Projects.CreateProject(ctx, projectentity.CreateProjectRequest{UserID: call.UserID, TeamID: teamID,
		Fields: *f, IssueKey: args.IssueKey, WorkspaceID: call.WorkspaceID})
	if err != nil {
		return answer(nil, ps.keyHint(ctx, call, teamID, err))
	}
	return answer(projectmapper.FromProjectDetailEntityToHTTPResponse(d), nil)
}

// keyHint adds to a refusal to create a team's project what its first one
// needs while the team has no issue key. Any other refusal is answered as
// it is.
func (ps *workspaceTools) keyHint(ctx context.Context, call addon.ToolCall, teamID int64, err error) error {
	teams, lerr := ps.teamParts.Shares.ListUserTeams(ctx, call.UserID)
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

func (ps *workspaceTools) handleUpdateProject(ctx context.Context, call addon.ToolCall, args WorkspaceUpdateProjectParams) (string, error) {
	if args.Status != nil && projectentity.ParseProjectStatus(*args.Status) == projectentity.ProjectStatusArchived {
		return answer(nil, errArchiving)
	}
	f := teamtools.ProjectChanges(args.ProjectEdit, args.Status, args.ProjectPlanEdit, nil)
	if f == nil {
		return answer(nil, teamtools.ErrLeadID)
	}
	ref, err := ps.openProject(ctx, call, args.ProjectID)
	if err != nil {
		return answer(nil, err)
	}
	p, err := ps.teamParts.Projects.UpdateProject(ctx, projectentity.UpdateProjectRequest{UserID: ref.UserID, TeamID: ref.TeamID,
		ProjectID: ref.ProjectID, Version: args.Version, Fields: *f})
	return answer(projectmapper.FromProjectEntityToHTTPResponse(p), err)
}

func (ps *workspaceTools) handleAddMilestone(ctx context.Context, call addon.ToolCall, args WorkspaceAddMilestoneParams) (string, error) {
	ref, err := ps.openProject(ctx, call, args.ProjectID)
	if err != nil {
		return answer(nil, err)
	}
	m, err := ps.teamParts.Projects.CreateMilestone(ctx, ref, args.NewMilestone.Fields())
	return answer(projectmapper.FromProjectMilestoneEntityToHTTPResponse(m), err)
}

func (ps *workspaceTools) handleUpdateMilestone(ctx context.Context, call addon.ToolCall, args WorkspaceUpdateMilestoneParams) (string, error) {
	ref, err := ps.openProject(ctx, call, args.ProjectID)
	if err == nil {
		ref, err = args.MilestoneRef(ref)
	}
	if err != nil {
		return answer(nil, err)
	}
	m, err := ps.teamParts.Projects.UpdateMilestone(ctx, ref, args.MilestoneEdit.Fields())
	return answer(projectmapper.FromProjectMilestoneEntityToHTTPResponse(m), err)
}

// openProjects are the projects of reach that are not archived.
func openProjects(reach []projectentity.WorkspaceProject) []projectentity.WorkspaceProject {
	return slices.DeleteFunc(slices.Clone(reach), func(p projectentity.WorkspaceProject) bool {
		return p.Project.Status == projectentity.ProjectStatusArchived
	})
}

// teamsOf are the teams of projects, each once, in their order.
func teamsOf(projects []projectentity.WorkspaceProject) []int64 {
	var teams []int64
	for _, p := range projects {
		if !slices.Contains(teams, p.Project.TeamID) {
			teams = append(teams, p.Project.TeamID)
		}
	}
	return teams
}

// projectNames names projects for a refusal: each name with its id.
func projectNames(projects []projectentity.WorkspaceProject) string {
	names := make([]string, len(projects))
	for i, p := range projects {
		names[i] = fmt.Sprintf("%s (%s)", p.Project.Name, monoflake.ID(p.Project.ID).String())
	}
	return strings.Join(names, ", ")
}

// keyed are the projects of the team whose issue key is key; an error when
// two of the workspace's teams use it.
func keyed(projects []projectentity.WorkspaceProject, key string) ([]projectentity.WorkspaceProject, error) {
	out := slices.DeleteFunc(slices.Clone(projects), func(p projectentity.WorkspaceProject) bool { return p.TeamKey != key })
	if len(teamsOf(out)) > 1 {
		return nil, fmt.Errorf("the key %s is used by more than one team this workspace works with: send the issue's id", key)
	}
	return out, nil
}

// issue is an issue of a project this workspace works on, by its id or its
// identifier, with its ref by id; any other is not found.
func (ps *workspaceTools) issue(ctx context.Context, call addon.ToolCall, issue string) (projectentity.IssueRef, projectentity.IssueDetail, error) {
	ref, err := teamtools.IssueRef(issue, call.UserID)
	if err != nil {
		return projectentity.IssueRef{}, projectentity.IssueDetail{}, err
	}
	projects, err := ps.reach(ctx, call)
	if err != nil {
		return projectentity.IssueRef{}, projectentity.IssueDetail{}, err
	}
	if len(projects) == 0 {
		return projectentity.IssueRef{}, projectentity.IssueDetail{}, ps.notReached(ctx, call)
	}
	if ref.Key != "" {
		if projects, err = keyed(projects, ref.Key); err != nil {
			return projectentity.IssueRef{}, projectentity.IssueDetail{}, err
		}
	}
	for _, team := range teamsOf(projects) {
		ref.TeamID = team
		d, err := ps.teamParts.Issues.GetIssue(ctx, *ref)
		if errors.Is(err, projectentity.ErrNotFound) {
			continue
		}
		if err != nil {
			return projectentity.IssueRef{}, projectentity.IssueDetail{}, err
		}
		if inReach(projects, d.Issue.ProjectID) {
			d.BlockedBy, d.Blocks = titledInReach(projects, d.BlockedBy), titledInReach(projects, d.Blocks)
			return projectentity.IssueRef{UserID: call.UserID, TeamID: team, IssueID: d.Issue.ID}, d, nil
		}
	}
	return projectentity.IssueRef{}, projectentity.IssueDetail{}, projectentity.ErrNotFound
}

// inReach is whether project is one of projects.
func inReach(projects []projectentity.WorkspaceProject, project int64) bool {
	return slices.ContainsFunc(projects, func(p projectentity.WorkspaceProject) bool { return p.Project.ID == project })
}

// titledInReach are an issue's blockers, or the issues it blocks, with the
// title of each in a project the workspace is not on left out: the agent
// sees that it waits, and on what, but reads no more of another project
// than a search row's openBlockers gives.
func titledInReach(projects []projectentity.WorkspaceProject, edges []projectentity.IssueBlocker) []projectentity.IssueBlocker {
	for i := range edges {
		if !inReach(projects, edges[i].ProjectID) {
			edges[i].Title = ""
		}
	}
	return edges
}

func (ps *workspaceTools) handleSearchIssues(ctx context.Context, call addon.ToolCall, args WorkspaceSearchIssuesParams) (string, error) {
	reach, err := ps.reach(ctx, call)
	if err != nil {
		return answer(nil, err)
	}
	if len(reach) == 0 {
		return answer(nil, ps.noProject(ctx, call))
	}
	in := openProjects(reach)
	if args.ProjectID != "" {
		_, p, err := ps.projectIn(ctx, call, reach, args.ProjectID)
		if err != nil {
			return answer(nil, err)
		}
		if err := teamtools.Searchable(p); err != nil {
			return answer(nil, err)
		}
		in = []projectentity.WorkspaceProject{{Project: p}}
	} else if ref, _ := teamtools.IssueRef(args.Q, call.UserID); ref != nil && ref.Key != "" {
		if in, err = keyed(in, ref.Key); err != nil {
			return answer(nil, err)
		}
		if len(in) == 0 {
			return answer(projectmapper.FromIssuePageEntityToHTTPResponse(projectentity.IssuePage{Issues: []projectentity.Issue{}}), nil)
		}
	}
	teams := teamsOf(in)
	switch {
	case len(teams) == 0:
		return answer(nil, errors.New("every project of this workspace is archived: get an issue by its id or identifier"))
	case len(teams) > 1:
		return answer(nil, fmt.Errorf("this workspace works on projects of %d teams: send projectId, one of %s", len(teams), projectNames(in)))
	}
	rq := args.IssueFilter.Request(call.UserID, teams[0])
	if rq == nil {
		return answer(nil, teamtools.ErrIssueFilter)
	}
	if rq.ProjectID == 0 {
		for _, p := range in {
			rq.ProjectIDs = append(rq.ProjectIDs, p.Project.ID)
		}
	}
	page, err := ps.teamParts.Issues.SearchIssues(ctx, *rq)
	return answer(projectmapper.FromIssuePageEntityToHTTPResponse(page), err)
}

func (ps *workspaceTools) handleGetIssue(ctx context.Context, call addon.ToolCall, args WorkspaceGetIssueParams) (string, error) {
	_, d, err := ps.issue(ctx, call, args.IssueID)
	if err != nil {
		return answer(nil, err)
	}
	return answer(projectmapper.FromIssueDetailEntityToHTTPResponse(d), nil)
}

// issueProject is the project an issue is filed in when the call names
// none: the project of the issue the calling task is on, else the
// workspace's only project that is not archived.
func (ps *workspaceTools) issueProject(ctx context.Context, call addon.ToolCall) (projectentity.ProjectRef, error) {
	if call.TaskID != 0 {
		issueID, err := ps.teamParts.Shares.TaskIssue(ctx, call.TaskID)
		if err != nil {
			return projectentity.ProjectRef{}, err
		}
		if issueID != 0 {
			_, d, err := ps.issue(ctx, call, monoflake.ID(issueID).String())
			if err != nil {
				return projectentity.ProjectRef{}, err
			}
			return projectentity.ProjectRef{UserID: call.UserID, TeamID: d.Issue.TeamID, ProjectID: d.Issue.ProjectID}, nil
		}
	}
	reach, err := ps.reach(ctx, call)
	if err != nil {
		return projectentity.ProjectRef{}, err
	}
	in := openProjects(reach)
	switch len(in) {
	case 0:
		if len(reach) == 0 {
			return projectentity.ProjectRef{}, ps.noProject(ctx, call)
		}
		return projectentity.ProjectRef{}, errors.New("every project of this workspace is archived: an issue goes in one that is not")
	case 1:
		return projectentity.ProjectRef{UserID: call.UserID, TeamID: in[0].Project.TeamID, ProjectID: in[0].Project.ID}, nil
	}
	return projectentity.ProjectRef{}, fmt.Errorf("this workspace works on %d projects: send projectId, one of %s", len(in), projectNames(in))
}

func (ps *workspaceTools) handleCreateIssue(ctx context.Context, call addon.ToolCall, args WorkspaceCreateIssueParams) (string, error) {
	var ref projectentity.ProjectRef
	var err error
	if args.ProjectID != "" {
		ref, err = ps.project(ctx, call, args.ProjectID)
	} else {
		ref, err = ps.issueProject(ctx, call)
	}
	if err != nil {
		return answer(nil, err)
	}
	f := args.NewIssue.Fields(monoflake.ID(ref.ProjectID).String())
	if f == nil {
		return answer(nil, teamtools.ErrIssueIDs)
	}
	d, err := ps.teamParts.Issues.CreateIssue(ctx, projectentity.CreateIssueRequest{UserID: ref.UserID, TeamID: ref.TeamID, Fields: *f})
	return answer(projectmapper.FromIssueDetailEntityToHTTPResponse(d), err)
}

func (ps *workspaceTools) handleUpdateIssue(ctx context.Context, call addon.ToolCall, args WorkspaceUpdateIssueParams) (string, error) {
	f := teamtools.IssueChanges(args.IssueEdit, nil, args.IssuePlanEdit, nil)
	if f == nil {
		return answer(nil, teamtools.ErrIssueIDs)
	}
	ref, _, err := ps.issue(ctx, call, args.IssueID)
	if err != nil {
		return answer(nil, err)
	}
	i, err := ps.teamParts.Issues.UpdateIssue(ctx, projectentity.UpdateIssueRequest{UserID: ref.UserID, TeamID: ref.TeamID,
		IssueID: ref.IssueID, Version: args.Version, Fields: *f})
	return answer(projectmapper.FromIssueEntityToHTTPResponse(i), err)
}

// workspaceProjects is what workspace get adds: the projects this
// workspace works on that are not archived, with their milestones, or
// nothing when there are none or they cannot be read.
func (ps *workspaceTools) workspaceProjects(ctx context.Context, call addon.ToolCall) (string, error) {
	projects, err := ps.teamParts.Projects.WorkspaceProjects(ctx, call.UserID, call.WorkspaceID, true)
	if err != nil {
		return "", nil
	}
	if projects = openProjects(projects); len(projects) == 0 {
		return "", nil
	}
	return "\n\nProjects (the project and issue tools work on these):\n" + string(projectmapper.FromWorkspaceProjectEntitiesToHTTPResponse(projects)), nil
}
