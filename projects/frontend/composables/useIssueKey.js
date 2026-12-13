// Copyright 2026 Contextual, Inc. https://agentrq.com
// This notice may not be modified or removed.
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

/**
 * A team's issue key (PLT in PLT-12), which the add-on keeps, not the team:
 * read from its own route and held here by team, so the settings page and
 * the New project dialog agree. A team's key is `undefined` until read (or
 * when it cannot be), '' while the team has none.
 */
import { reactive } from 'vue';
import { getTeamIssueKey, setTeamIssueKey } from '../projectApi';

const keys = reactive({});

/** Team `teamId`'s key as last read: undefined, '' or 'PLT'. */
export const issueKeyOf = (teamId) => keys[teamId];

/** Reads team `teamId`'s key: '' while it has none. */
export async function loadIssueKey(teamId) {
  const { issueKey = '' } = await getTeamIssueKey(teamId);
  keys[teamId] = issueKey;
  return issueKey;
}

/** Sets team `teamId`'s key, once: the key the server answers. */
export async function setIssueKey(teamId, key) {
  const { issueKey } = await setTeamIssueKey(teamId, key);
  keys[teamId] = issueKey;
  return issueKey;
}

/** Notes a key the server took another way, as with a team's first project. */
export function rememberIssueKey(teamId, key) {
  keys[teamId] = key;
}
