// Copyright 2026 Contextual, Inc. https://agentrq.com
// This notice may not be modified or removed.
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

/**
 * The tab the app draws: a fork's parent found from the workspace list, or
 * read when the list does not hold it, and a webhook's page left behind on
 * the route when another tab is picked.
 */

import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest'
import { createApp, h, nextTick, reactive } from 'vue'
import { createPinia } from 'pinia'
import { createMemoryHistory, createRouter } from 'vue-router'

const core = vi.hoisted(() => ({ getWorkspace: vi.fn() }))
vi.mock('../../../agentrq/frontend/src/api', async (original) => ({ ...(await original()), getWorkspace: core.getWorkspace }))
// The panel has tests of its own: here only what it is given matters.
vi.mock('../components/WebhooksPanel.vue', () => ({
  default: {
    props: ['workspaceId', 'readOnly', 'parentId', 'parentName'],
    render() {
      return h('div', { 'data-test': 'panel', 'data-props': JSON.stringify(this.$props) })
    },
  },
}))

const { default: WebhooksTab } = await import('../components/WebhooksTab.vue')
const { useWorkspaceStore } = await import('../../../agentrq/frontend/src/stores/workspaceStore')
const { toasts } = (await import('../../../agentrq/frontend/src/composables/useToasts')).useToasts()

const settle = () => new Promise((r) => setTimeout(r, 0))
const flush = async () => { for (let i = 0; i < 4; i++) await settle() }
const apps = []

async function mount(initial = {}, { path = '/workspaces/ws1/settings?tab=addon-webhook-webhooks', workspaces = [] } = {}) {
  const el = document.createElement('div')
  document.body.append(el)
  const router = createRouter({ history: createMemoryHistory(), routes: [{ path: '/:any(.*)*', component: { render: () => null } }] })
  await router.push(path)
  const pinia = createPinia()
  const state = reactive({ shown: true, workspaceId: 'ws1', isFork: false, ...initial })
  const app = createApp({ render: () => (state.shown ? h(WebhooksTab, { workspaceId: state.workspaceId, isFork: state.isFork }) : null) })
  app.use(router)
  app.use(pinia)
  useWorkspaceStore(pinia).workspaces = workspaces
  app.mount(el)
  apps.push(app)
  await flush()
  const props = () => JSON.parse(el.querySelector('[data-test="panel"]').dataset.props)
  return { el, router, state, props }
}

beforeEach(() => {
  core.getWorkspace.mockReset()
  toasts.value = []
})

afterEach(() => {
  while (apps.length) apps.pop().unmount()
  document.body.innerHTML = ''
})

describe('the Webhooks settings tab', () => {
  it('lets a workspace that is no fork change its own', async () => {
    const { props } = await mount()
    expect(props()).toEqual({ workspaceId: 'ws1', readOnly: false, parentId: '', parentName: '' })
    expect(core.getWorkspace).not.toHaveBeenCalled()
  })

  it('shows a fork its parent\'s, named from the workspace list', async () => {
    const { props } = await mount({ isFork: true }, { workspaces: [{ id: 'ws1', forkOfId: 7, forkOf: { name: 'api' } }] })
    expect(props()).toEqual({ workspaceId: 'ws1', readOnly: true, parentId: '7', parentName: 'api' })
    expect(core.getWorkspace).not.toHaveBeenCalled()
  })

  it('reads a fork the list does not hold yet, once it is known to be one', async () => {
    core.getWorkspace.mockResolvedValue({ workspace: { id: 'ws1', forkOfId: 'p1' } })
    const { state, props } = await mount({}, { workspaces: [{ id: 'p1', name: 'api' }] })
    state.isFork = true
    await flush()
    expect(core.getWorkspace).toHaveBeenCalledWith('ws1')
    expect(props()).toMatchObject({ readOnly: true, parentId: 'p1', parentName: 'api' })
  })

  it('names no parent before the fork is read, and says why it could not be', async () => {
    core.getWorkspace.mockRejectedValue(new Error('Failed to fetch workspace'))
    const { props } = await mount({ isFork: true })
    expect(props()).toMatchObject({ readOnly: true, parentId: '', parentName: 'its parent' })
    expect(toasts.value.map((t) => t.message)).toContain('Failed to fetch workspace')
  })

  it('keeps a read that comes back after the tab moved to another workspace out', async () => {
    let answer
    core.getWorkspace.mockReturnValueOnce(new Promise((r) => { answer = r }))
    core.getWorkspace.mockResolvedValueOnce({ workspace: { id: 'ws2', forkOfId: 'p2' } })
    const { state, props } = await mount({ isFork: true })
    state.workspaceId = 'ws2'
    await flush()
    answer({ workspace: { id: 'ws1', forkOfId: 'p1' } })
    await flush()
    expect(props()).toMatchObject({ workspaceId: 'ws2', parentId: 'p2' })
  })

  it('leaves a webhook\'s page when another tab is picked, so coming back opens the list', async () => {
    const { router, state } = await mount({}, { path: '/workspaces/ws1/settings?tab=addon-webhook-webhooks&webhook=h1&x=1' })
    state.shown = false
    await flush()
    expect(router.currentRoute.value.query).toEqual({ tab: 'addon-webhook-webhooks', x: '1' })
  })

  it('changes nothing on the route when there is no webhook page to leave', async () => {
    const cases = [
      '/workspaces/ws1/settings?tab=addon-webhook-webhooks',
      '/workspaces/ws1/settings?tab=general&webhook=h1',
    ]
    for (const path of cases) {
      const { router, state } = await mount({}, { path })
      const before = router.currentRoute.value.fullPath
      state.shown = false
      await flush()
      expect(router.currentRoute.value.fullPath).toBe(before)
    }
  })

  it('changes nothing when the settings page itself is left', async () => {
    const { router, state } = await mount()
    await router.push('/workspaces/ws2/settings?tab=addon-webhook-webhooks&webhook=h9')
    state.shown = false
    await nextTick()
    await flush()
    expect(router.currentRoute.value.fullPath).toBe('/workspaces/ws2/settings?tab=addon-webhook-webhooks&webhook=h9')
  })
})
