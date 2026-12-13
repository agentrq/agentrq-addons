// Copyright 2026 Contextual, Inc. https://agentrq.com
// This notice may not be modified or removed.
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

// The webhook add-on's part of the web app: one tab in a workspace's settings.
import WebhooksTab from './components/WebhooksTab.vue'
import { ADDON, TAB, WEBHOOK_ICON } from './utils/webhooks'

export default {
  name: ADDON,
  workspaceSettingsTabs: [{ id: TAB, label: 'Webhooks', icon: WEBHOOK_ICON, component: WebhooksTab }],
}
