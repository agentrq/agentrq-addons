// Copyright 2026 Contextual, Inc. https://agentrq.com
// This notice may not be modified or removed.
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

import { createHash, randomBytes } from 'node:crypto'
import { test, expect } from '../../agentrq/qa/lib/fixtures.js'

// The webhook tool is the supervisor's alone: an account's agent connected
// as the person manages a workspace's webhooks with it, and a workspace's
// own agent never sees it. It runs on the controller the Webhooks tab uses,
// so what it makes is the tab's too.

const API = '/api/v1'
const REDIRECT = 'http://127.0.0.1:9/qa-callback'

const base64url = (b) => b.toString('base64url')

// Connects as an MCP client does: registers, has the person allow it on the
// consent page, and trades the code for a supervisor token.
async function supervisorToken(page) {
  const reg = await page.request.post('/mcp/oauth2/register', {
    data: { redirect_uris: [REDIRECT], client_name: 'agentrq-pro QA' },
  })
  expect(reg.status(), await reg.text()).toBe(201)
  const clientId = (await reg.json()).client_id
  const verifier = base64url(randomBytes(32))
  const challenge = base64url(createHash('sha256').update(verifier).digest())
  const q = new URLSearchParams({
    response_type: 'code', client_id: clientId, redirect_uri: REDIRECT,
    code_challenge: challenge, code_challenge_method: 'S256', state: 'qa',
  })
  await page.goto(`/mcp/oauth2/authorize?${q}`)
  const back = page.waitForRequest((r) => r.url().startsWith(REDIRECT))
  await page.getByTestId('consent-allow').click()
  const code = new URL((await back).url()).searchParams.get('code')
  expect(code).toBeTruthy()
  const tok = await page.request.post('/mcp/oauth2/token', {
    form: { grant_type: 'authorization_code', code, code_verifier: verifier, redirect_uri: REDIRECT, client_id: clientId },
  })
  expect(tok.ok(), await tok.text()).toBe(true)
  return (await tok.json()).access_token
}

// An MCP client on url: calls resolve to the JSON-RPC result.
async function mcpClient(page, url, headers = {}) {
  const base = { 'Content-Type': 'application/json', Accept: 'application/json, text/event-stream', ...headers }
  let session, id = 0
  const rpc = async (method, params) => {
    const res = await page.request.post(url, {
      headers: session ? { ...base, 'mcp-session-id': session } : base,
      data: { jsonrpc: '2.0', ...(params === undefined ? {} : { params }), ...(method.startsWith('notifications/') ? {} : { id: ++id }), method },
    })
    expect(res.ok(), `${method} answered ${res.status()}: ${await res.text()}`).toBe(true)
    session ??= res.headers()['mcp-session-id']
    const text = await res.text()
    if (!text) return null
    const data = text.split('\n').find((l) => l.startsWith('data: '))
    const msg = JSON.parse(data ? data.slice(6) : text)
    expect(msg.error, JSON.stringify(msg.error)).toBeUndefined()
    return msg.result
  }
  await rpc('initialize', { protocolVersion: '2025-06-18', capabilities: {}, clientInfo: { name: 'agentrq-pro-qa', version: '0' } })
  await rpc('notifications/initialized')
  const tools = async () => (await rpc('tools/list', {})).tools.map((t) => t.name)
  // A tool's answer: whether it is an error, and its text, parsed when it
  // is JSON.
  const call = async (name, args) => {
    const r = await rpc('tools/call', { name, arguments: args })
    const text = r.content.map((c) => c.text).join('')
    try { return { isError: !!r.isError, text, json: JSON.parse(text) } } catch { return { isError: !!r.isError, text } }
  }
  return { tools, call }
}

test('the supervisor manages a workspace\'s webhooks; its agents never see the tool', async ({ page, workspace }) => {
  const sup = await mcpClient(page, '/mcp', { Authorization: `Bearer ${await supervisorToken(page)}` })
  expect(await sup.tools()).toContain('webhook')

  const { token } = await (await page.request.get(`${API}/workspaces/${workspace.id}/token`)).json()
  const agent = await mcpClient(page, `/mcp/${workspace.id}?token=${encodeURIComponent(token)}`)
  const agentTools = await agent.tools()
  expect(agentTools).not.toContain('webhook')
  // Projects' tools are a workspace's, so the list did come from a server
  // with the add-ons on.
  expect(agentTools).toContain('project')

  const webhook = (action, payload) => sup.call('webhook', { action, ...(payload ? { payload } : {}) })
  const types = await webhook('eventTypes')
  expect(types.isError, types.text).toBe(false)
  expect(types.json.eventTypes.map((t) => t.type)).toContain('task.created')
  const none = await webhook('list', { workspaceId: workspace.id })
  expect(none.json, none.text).toEqual({ webhooks: [] })

  // The Webhooks tab's own rules hold: an endpoint the server may not reach
  // is checked and refused before anything is saved, and the agent is told
  // why. The run's server can reach no endpoint to save one, so the actions
  // past create are the unit tests'.
  const refused = await webhook('create', { workspaceId: workspace.id, url: 'http://127.0.0.1:9/agentrq-qa', events: ['task.*'] })
  expect(refused.isError).toBe(true)
  expect(refused.text).toMatch(/endpoint|loopback|private|https/i)
  expect((await webhook('list', { workspaceId: workspace.id })).json).toEqual({ webhooks: [] })

  // Another account's workspace, or none: not found, as on the tab.
  const missing = await webhook('list', { workspaceId: '0nXUJyJ5Te5' })
  expect(missing.isError, missing.text).toBe(true)
})
