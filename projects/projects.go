// Copyright 2026 Contextual, Inc. https://agentrq.com
// This notice may not be modified or removed.
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

// Package projects is the projects add-on: a team's projects, their
// milestones, links and workspaces, and their issues, which a member's
// task works on. A server built with it imports it for its init.
package projects

import (
	"cmp"
	"context"
	"errors"
	"net/url"
	"strings"
	"time"

	zlog "github.com/rs/zerolog/log"

	"github.com/agentrq/agentrq-pro/projects/internal/issue"
	"github.com/agentrq/agentrq-pro/projects/internal/issuelink"
	"github.com/agentrq/agentrq-pro/projects/internal/license"
	"github.com/agentrq/agentrq-pro/projects/internal/project"
	"github.com/agentrq/agentrq-pro/projects/internal/projectapi"
	"github.com/agentrq/agentrq-pro/projects/internal/projectconfig"
	"github.com/agentrq/agentrq-pro/projects/internal/projectentity"
	"github.com/agentrq/agentrq-pro/projects/internal/projectevent"
	"github.com/agentrq/agentrq-pro/projects/internal/projectlive"
	"github.com/agentrq/agentrq-pro/projects/internal/projectmapper"
	"github.com/agentrq/agentrq-pro/projects/internal/projectmcp"
	"github.com/agentrq/agentrq-pro/projects/internal/projectmodel"
	"github.com/agentrq/agentrq-pro/projects/internal/projectrepo"
	"github.com/agentrq/agentrq-pro/projects/internal/ratelimit"
	"github.com/agentrq/agentrq-pro/projects/internal/workspacetools"
	"github.com/agentrq/agentrq/backend/addon"
)

// AddOn is the add-on as it registers.
var AddOn = addon.AddOn{
	Name:       "projects",
	Block:      projectconfig.Block,
	Defaults:   []byte(projectconfig.Defaults),
	Models:     projectmodel.Models(),
	Hooks:      projectrepo.Hooks(hookSlot),
	Check:      check,
	Build:      build,
	Telemetry:  projectevent.Telemetry(),
	License:    "PolyForm Noncommercial License 1.0.0",
	LicenseURL: "https://github.com/agentrq/agentrq-pro/blob/main/LICENSE.md",
	// Whom to ask for a commercial license.
	LicenseEmail:   "hi@agentrq.com",
	LicenseSubject: "Commercial License for Projects Add-on",
}

// hookSlot is whom the hooks tell of their changes: they run while the
// add-on is off too, and tell nobody until Build sets it.
var hookSlot = &projectrepo.HookSlot{}

func init() { addon.Register(AddOn) }

// now is the clock license keys are checked by, and checkLicense the
// check; tests replace them.
var (
	now          = time.Now
	checkLicense = license.Check
)

// check refuses a block an admin may not save: a negative cap, or a license
// key that is set and is not genuine, or not for this add-on. AgentRQ runs
// it at every start too, so a key that has merely ended passes: it must not
// stop the server, and the start logs it.
func check(c addon.Config) error {
	cfg, err := projectconfig.Load(c)
	if err != nil {
		return err
	}
	if strings.TrimSpace(cfg.LicenseKey) == "" {
		return nil
	}
	_, err = checkLicense(cfg.LicenseKey, now())
	if errors.Is(err, license.ErrNotCurrent) {
		return nil
	}
	return err
}

// licensed logs whether the server runs the add-on under a commercial
// license, which its terms need for any commercial use, and reports it.
// Without a key that verifies for this server, the add-on still runs: the
// PolyForm Noncommercial License lets anyone use it for noncommercial ends.
func licensed(key, origin string) bool {
	if strings.TrimSpace(key) == "" {
		zlog.Info().Msg("[projects] no license key: the add-on is for noncommercial use only (PolyForm Noncommercial License 1.0.0); for a commercial license, email hi@agentrq.com")
		return false
	}
	l, err := checkLicense(key, now())
	if err == nil {
		err = l.For(hostOf(origin))
	}
	if err != nil {
		zlog.Warn().Err(err).Msg("[projects] the license key is refused: the add-on is for noncommercial use only")
		return false
	}
	ev := zlog.Info().Str("server", l.ServerName).Str("type", l.Type)
	if !l.ExpiresAt.IsZero() {
		ev = ev.Time("until", l.ExpiresAt)
	}
	ev.Msg("[projects] licensed")
	return true
}

// keyFor is the add-on's own license key, or else the server's: one key from
// Contextual, Inc. may license the server and its add-ons together.
func keyFor(own, server string) string {
	return cmp.Or(strings.TrimSpace(own), strings.TrimSpace(server))
}

// hostOf is the host of the server's origin, which a license names.
func hostOf(origin string) string {
	u, err := url.Parse(origin)
	if err != nil {
		return ""
	}
	return u.Hostname()
}

func build(h addon.Host) (addon.Parts, error) {
	cfg, err := projectconfig.Load(h.Config)
	if err != nil {
		return addon.Parts{}, err
	}
	licensed(keyFor(cfg.LicenseKey, h.LicenseKey), h.Origin)
	repo := projectrepo.New(h.DB, h.Caller)
	live := projectlive.New(repo, projectlive.Host{Count: h.Count, Live: h.Live, Listening: h.Listening,
		AnyListening: h.AnyListening, Events: h.Events})
	links := issuelink.New(issuelink.Params{Repository: repo, Events: live, Caller: h.Caller, NextID: h.NextID,
		Origin: h.Origin, MaxLinksPerIssue: cfg.MaxLinksPerIssue})
	limits := createLimits{projects: ratelimit.NewBudget(cfg.MaxCreatesPerMinute), issues: ratelimit.NewBudget(cfg.MaxCreatesPerMinute)}
	projects := project.New(project.Params{Repository: repo, NextID: h.NextID, Events: live, Caller: h.Caller,
		Limiter: limits, Origin: h.Origin, Caps: projectconfig.ProjectCaps(cfg)})
	issues := issue.New(issue.Params{Repository: repo, CreateTask: h.CreateTask, Bodies: links, Agents: agentNames(h.AgentNames), NextID: h.NextID,
		Events: live, Caller: h.Caller, Limiter: limits, Origin: h.Origin, Caps: projectconfig.IssueCaps(cfg)})
	ws := workspacetools.TeamParts{Projects: projects, Issues: issues, Shares: repo}
	hookSlot.Set(projectrepo.HookHost{Caller: h.Caller, Notify: live})
	return addon.Parts{
		Routes:                 projectapi.Routes(projects, issues, h.UserID),
		Start:                  live.Follow,
		Messages:               links.FromMessage,
		WorkspaceTools:         workspacetools.Tools(ws),
		WorkspaceGet:           workspacetools.Get(ws),
		SupervisorTools:        projectmcp.Tools(projectmcp.Parts{Projects: projects, Issues: issues, Teams: repo}),
		SupervisorInstructions: projectmcp.Instructions,
		Triggers:               triggerTarget(repo, issues),
	}, nil
}

// createLimits are an account's budgets of projects and, apart, issues
// created in a minute.
type createLimits struct{ projects, issues *ratelimit.Budget }

func (l createLimits) AllowProject(userID int64) bool { return l.projects.Allow(userID) }
func (l createLimits) AllowIssue(userID int64) bool   { return l.issues.Allow(userID) }

// triggerChecker refuses a trigger into a project its owner may not make
// issues in.
type triggerChecker interface {
	CheckTrigger(ctx context.Context, userID, projectID int64) error
	DeleteTrigger(ctx context.Context, triggerID int64) error
}

// errArchived refuses a trigger into an archived project.
var errArchived = &projectentity.TeamError{Kind: projectentity.TeamConflict, Message: "the project is archived: unarchive it first"}

// triggerTarget lets an event's trigger create an issue in a team's
// project, as its owner, with the event's id as its trigger id, as a
// triggered task has. An archived project, or one whose team the owner
// left, is refused; an event lists the issues it created as "issues".
func triggerTarget(repo triggerChecker, issues issue.Triggers) *addon.TriggerTarget {
	return &addon.TriggerTarget{
		Kind: "project",
		Key:  "issues",
		Check: func(ctx context.Context, t addon.Trigger) error {
			err := repo.CheckTrigger(ctx, t.UserID, t.TargetID)
			if errors.Is(err, projectrepo.ErrProjectArchived) {
				return errArchived
			}
			return err
		},
		Fire: func(ctx context.Context, t addon.Trigger, title, body string) error {
			_, err := issues.CreateTriggeredIssue(ctx, projectentity.TriggeredIssueRequest{
				UserID: t.UserID, ProjectID: t.TargetID, TriggerID: t.EventID, Title: title, Description: body,
			})
			if errors.Is(err, projectentity.ErrNotFound) {
				// Its project went, or its owner left the team, since it was
				// checked: it fires into nothing from now on.
				return repo.DeleteTrigger(ctx, t.ID)
			}
			return err
		},
		Made: func(ctx context.Context, userID, eventID int64) (any, error) {
			rows, err := issues.ListEventIssues(ctx, userID, eventID)
			if err != nil {
				return nil, err
			}
			return projectmapper.FromEventIssueEntitiesToViews(rows), nil
		},
	}
}

// agentNames names agents as the server does, through the host: a new
// agent's name is written to its table only a while after its first change.
type agentNames func(ctx context.Context, agentIDs []int64) (map[int64]string, error)

func (f agentNames) Names(ctx context.Context, agentIDs, _ []int64) (map[int64]string, map[int64]string, error) {
	names, err := f(ctx, agentIDs)
	return names, nil, err
}
