// Copyright 2026 Contextual, Inc. https://agentrq.com
// This notice may not be modified or removed.
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

/** The add-on as the app registers it: its name, and its one settings tab. */

import { describe, it, expect } from 'vitest'
import webhook from '../index.js'
import WebhooksTab from '../components/WebhooksTab.vue'
import { SETTINGS_TAB, WEBHOOK_ICON } from '../utils/webhooks'
import { workspaceSettingsTabs } from '../../../agentrq/frontend/src/addons'

describe('the webhook add-on', () => {
  it('is the server add-on\'s name, with a Webhooks tab', () => {
    expect(webhook.name).toBe('webhook')
    expect(webhook.workspaceSettingsTabs).toEqual([{ id: 'webhooks', label: 'Webhooks', icon: WEBHOOK_ICON, component: WebhooksTab }])
  })

  it('has the tab id the app gives it, which its links name', () => {
    expect(workspaceSettingsTabs([webhook]).map((t) => t.id)).toEqual([SETTINGS_TAB])
  })
})
