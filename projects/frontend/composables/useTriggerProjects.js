// Copyright 2026 Contextual, Inc. https://agentrq.com
// This notice may not be modified or removed.
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

/**
 * The projects an event's trigger may create its issues in, as the app's
 * trigger form takes a target (`targetKind: 'project'`): every project of
 * every team the person is in, archived ones included, so a trigger into one
 * still shows its project's name. The picker offers only the others.
 */
import { listTeams, searchProjects } from '../api';
import { PROJECT_STATUSES } from '../utils/projects';

// Archived projects come back only when named, so every status is.
const EVERY_STATUS = PROJECT_STATUSES.map((s) => s.value).join(',');
const PAGE = 50;
// A bound on the pages read for one team, past any team's cap on projects.
const MAX_PAGES = 20;

const target = (p) => ({ id: p.id, name: p.name, icon: p.icon, color: p.color, archived: p.status === 'archived' });

async function teamProjects(teamId, api) {
  const projects = [];
  let cursor = '';
  for (let page = 0; page < MAX_PAGES; page += 1) {
    const rs = await api.searchProjects(teamId, { status: EVERY_STATUS, limit: PAGE, cursor });
    projects.push(...(rs.projects ?? []).map(target));
    cursor = rs.nextCursor;
    if (!cursor) break;
  }
  return projects;
}

/**
 * [{ id, name, targets: [{ id, name, icon, color, archived }] }], one per
 * team; none when the teams cannot be read, so the form still offers the
 * workspaces.
 */
export async function loadTriggerTeams(api = { listTeams, searchProjects }) {
  try {
    const { teams = [] } = await api.listTeams();
    const targets = await Promise.all(teams.map((t) => teamProjects(t.id, api)));
    return teams.map((t, i) => ({ id: t.id, name: t.name, targets: targets[i] }));
  } catch {
    return [];
  }
}

/** A project by its id, with its team: { target, group } or null. */
export function findTriggerProject(groups, projectId) {
  for (const group of groups) {
    const found = group.targets.find((p) => p.id === projectId);
    if (found) return { target: found, group };
  }
  return null;
}
