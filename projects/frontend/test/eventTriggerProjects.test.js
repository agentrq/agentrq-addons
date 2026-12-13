// Copyright 2026 Contextual, Inc. https://agentrq.com
// This notice may not be modified or removed.
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

/**
 * The projects an event's trigger may create its issues in, as the app's
 * trigger form takes a target: every project of each of the person's teams,
 * archived ones marked, and one found again by its id.
 */

import { describe, it, expect, vi, afterEach } from 'vitest'

import { findTriggerProject, loadTriggerTeams } from '../composables/useTriggerProjects'

const API = '/api/v1'
const project = (over = {}) => ({ id: 'p1', name: 'Checkout', icon: 'bolt', color: 'blue', status: 'ongoing', summary: 'Pay', ...over })
const target = (over = {}) => ({ id: 'p1', name: 'Checkout', icon: 'bolt', color: 'blue', archived: false, ...over })

function serve(replies) {
  const seen = []
  vi.stubGlobal('fetch', vi.fn((url, init = {}) => {
    seen.push({ url, init })
    const [body, status] = replies[`${init.method || 'GET'} ${url}`] ?? [{ error: { message: 'not found' } }, 404]
    return Promise.resolve(new Response(JSON.stringify(body), { status }))
  }))
  return seen
}

afterEach(() => vi.unstubAllGlobals())

describe('loadTriggerTeams', () => {
  it('reads every project of each team, page by page, archived ones too and marked', async () => {
    const searchProjects = vi.fn(async (teamId, { cursor }) => (teamId === 'a'
      ? (cursor ? { projects: [project({ id: 'p2', status: 'archived' })], nextCursor: '' } : { projects: [project()], nextCursor: 'c1' })
      : {}))
    const listTeams = vi.fn(async () => ({ teams: [{ id: 'a', name: 'A' }, { id: 'b', name: 'B' }] }))
    const got = await loadTriggerTeams({ listTeams, searchProjects })
    expect(got).toEqual([{ id: 'a', name: 'A', targets: [target(), target({ id: 'p2', archived: true })] }, { id: 'b', name: 'B', targets: [] }])
    expect(searchProjects).toHaveBeenCalledWith('a', { status: 'backlog,notstarted,ongoing,blocked,completed,rejected,archived', limit: 50, cursor: '' })
    expect(searchProjects).toHaveBeenCalledWith('a', expect.objectContaining({ cursor: 'c1' }))
    expect(findTriggerProject(got, 'p2')).toEqual({ target: target({ id: 'p2', archived: true }), group: got[0] })
    expect(findTriggerProject(got, 'nope')).toBeNull()
  })

  it('stops at a bound on pages, and gives no teams when they cannot be read', async () => {
    const searchProjects = vi.fn(async () => ({ projects: [], nextCursor: 'again' }))
    await loadTriggerTeams({ listTeams: async () => ({ teams: [{ id: 'a', name: 'A' }] }), searchProjects })
    expect(searchProjects).toHaveBeenCalledTimes(20)
    expect(await loadTriggerTeams({ listTeams: async () => ({}), searchProjects })).toEqual([])
    expect(await loadTriggerTeams({ listTeams: async () => { throw new Error('down') }, searchProjects })).toEqual([])
  })

  it('reads through the API by default', async () => {
    const seen = serve({
      [`GET ${API}/teams`]: [{ teams: [{ id: 'a', name: 'A' }] }, 200],
      [`GET ${API}/teams/a/projects?status=backlog%2Cnotstarted%2Congoing%2Cblocked%2Ccompleted%2Crejected%2Carchived&limit=50`]: [{ projects: [project()], nextCursor: '' }, 200],
    })
    expect(await loadTriggerTeams()).toEqual([{ id: 'a', name: 'A', targets: [target()] }])
    expect(seen).toHaveLength(2)
  })
})
