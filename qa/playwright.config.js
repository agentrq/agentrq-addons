// Copyright 2026 Contextual, Inc. https://agentrq.com
// This notice may not be modified or removed.
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

// The add-ons' end-to-end checks: AgentRQ's own Playwright rig (its servers,
// ports, users and fixtures), running each add-on's <name>/qa/*.spec.js
// against the server built from this module, with every add-on the checks
// walk turned on. It imports no Playwright of its own: AgentRQ's qa folder has
// the one copy its fixtures use, and a second would refuse to load.
import { existsSync } from 'node:fs'
import { join, resolve } from 'node:path'

const root = resolve(import.meta.dirname, '..')

// The server with the add-ons in, built from this module (README): AgentRQ's
// rig would build its own, which has none. Set before AgentRQ's config is
// read, which hands it to the backend it starts.
const server = join(root, 'agentrq-server')
if (!process.env.QA_BACKEND_CMD) {
  if (!existsSync(server)) {
    throw new Error('qa: build the server first: go build -o agentrq-server github.com/agentrq/agentrq/backend/cmd/server')
  }
  process.env.QA_BACKEND_CMD = server
}
const { default: agentrq } = await import('../agentrq/qa/playwright.config.js')

// The add-ons' settings for the run: on, and caps low enough for a check to
// reach them.
const addOns = {
  AGENTRQ_PROJECTS_ENABLED: 'true',
  // Low, so team-projects.spec.js reaches a team's project cap.
  AGENTRQ_PROJECTS_MAX_PER_TEAM: '8',
  AGENTRQ_WEBHOOKS_ENABLED: 'true',
}

export default {
  ...agentrq,
  testDir: root,
  testMatch: '*/qa/*.spec.js',
  testIgnore: ['agentrq/**', 'node_modules/**'],
  outputDir: join(root, 'qa/test-results'),
  webServer: agentrq.webServer.map((s) => (s.name === 'backend' ? { ...s, env: { ...s.env, ...addOns } } : s)),
}
