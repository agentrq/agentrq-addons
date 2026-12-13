// Copyright 2026 Contextual, Inc. https://agentrq.com
// This notice may not be modified or removed.
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

// A workspace's events sent out to endpoints it registers, signed as Standard
// Webhooks signs them. A fork answers with its parent's. Every call goes
// through the app's apiFetch, so it renews the session and backs off as the
// app's own calls do.

import { API_BASE_URL, apiFetch } from '../../agentrq/frontend/src/api'

// The error keeps its status: the form tells a failed endpoint check (422)
// from the check's rate limit (429).
async function webhookJSON(path, init, fallback) {
  const res = await apiFetch(`${API_BASE_URL}${path}`, init)
  if (!res.ok) {
    const body = await res.json().catch(() => null)
    const err = new Error(body?.error?.message || fallback)
    err.status = res.status
    throw err
  }
  return res.status === 204 ? true : res.json()
}

const jsonInit = (method, body) => ({ method, headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(body) })

const webhooksPath = (workspaceId, webhookId) =>
  `/workspaces/${encodeURIComponent(workspaceId)}/webhooks${webhookId ? `/${encodeURIComponent(webhookId)}` : ''}`

// Every event a webhook may be sent, with what each means; webhook.tested and
// webhook.verification are listed but cannot be subscribed to.
export async function fetchWebhookEventTypes() {
  return webhookJSON('/webhooks/eventTypes', undefined, 'Failed to fetch webhook events')
}

export async function listWebhooks(workspaceId) {
  return webhookJSON(webhooksPath(workspaceId), undefined, 'Failed to fetch webhooks')
}

export async function getWebhook(workspaceId, webhookId) {
  return webhookJSON(webhooksPath(workspaceId, webhookId), undefined, 'Failed to fetch the webhook')
}

// Checks the endpoint first: it must echo the challenge of a signed
// webhook.verification. The answer's webhook carries its signing secret.
export async function createWebhook(workspaceId, { url, description = '', events, enabled = true }) {
  return webhookJSON(webhooksPath(workspaceId), jsonInit('POST', { url, description, events, enabled }), 'Failed to add the webhook')
}

// Changes the fields given. Turning it on, or moving it while on, checks the
// endpoint again.
export async function updateWebhook(workspaceId, webhookId, changes) {
  return webhookJSON(webhooksPath(workspaceId, webhookId), jsonInit('PATCH', changes), 'Failed to update the webhook')
}

export async function deleteWebhook(workspaceId, webhookId) {
  return webhookJSON(webhooksPath(workspaceId, webhookId), { method: 'DELETE' }, 'Failed to delete the webhook')
}

export async function revealWebhookSecret(workspaceId, webhookId) {
  return webhookJSON(`${webhooksPath(workspaceId, webhookId)}/secret/reveal`, { method: 'POST' }, 'Failed to reveal the secret')
}

// A new signing secret; the old one keeps signing beside it until
// previousSecretExpiresAt, a day on.
export async function rotateWebhookSecret(workspaceId, webhookId) {
  return webhookJSON(`${webhooksPath(workspaceId, webhookId)}/secret/rotate`, { method: 'POST' }, 'Failed to rotate the secret')
}

// Queues a webhook.tested event.
export async function testWebhook(workspaceId, webhookId) {
  return webhookJSON(`${webhooksPath(workspaceId, webhookId)}/test`, { method: 'POST' }, 'Failed to send a test event')
}

// A page of a webhook's deliveries, newest first; before is the last id of
// the page already shown. Each is its event, when, and its status: 0 while
// pending, -1 for no answer, else the last HTTP status. Kept 3 days.
export async function fetchWebhookDeliveries(workspaceId, webhookId, { before = '', limit = 25 } = {}) {
  const query = new URLSearchParams({ limit: String(limit) })
  if (before) query.set('before', before)
  return webhookJSON(`${webhooksPath(workspaceId, webhookId)}/deliveries?${query}`, undefined, 'Failed to fetch deliveries')
}
