<!--
  Copyright 2026 Contextual, Inc. https://agentrq.com
  This notice may not be modified or removed.
  SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
-->

<!-- The Webhooks tab of a workspace's settings, as the app draws an add-on's
     tab: with the workspace's id and whether it is a fork. A fork's webhooks
     are its parent's, shown here and changed there. -->
<template>
  <WebhooksPanel :key="workspaceId" :workspace-id="workspaceId" :read-only="isFork" :parent-id="parentId" :parent-name="parentLabel" />
</template>

<script setup>
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { getWorkspace } from '../../../agentrq/frontend/src/api'
import { parentName } from '../../../agentrq/frontend/src/composables/useWorkspaceForks'
import { useToasts } from '../../../agentrq/frontend/src/composables/useToasts'
import { useWorkspaceStore } from '../../../agentrq/frontend/src/stores/workspaceStore'
import WebhooksPanel from './WebhooksPanel.vue'
import { SETTINGS_TAB } from '../utils/webhooks'

const props = defineProps({
  workspaceId: { type: String, required: true },
  isFork: Boolean,
})

const route = useRoute()
const router = useRouter()
const store = useWorkspaceStore()
const { notifyError } = useToasts()

// The list's copy carries the parent's name; read on its own only when the
// list does not hold it yet.
const fetched = ref(null)
const entry = computed(() => store.getWorkspace(props.workspaceId) ?? fetched.value)
const parentId = computed(() => (props.isFork && entry.value?.forkOfId ? String(entry.value.forkOfId) : ''))
const parentLabel = computed(() => (props.isFork ? parentName(entry.value, store.workspaces) : ''))

watch(() => [props.workspaceId, props.isFork], async ([id, fork]) => {
  fetched.value = null
  if (!fork || store.getWorkspace(id)) return
  try {
    const { workspace } = await getWorkspace(id)
    if (id === props.workspaceId) fetched.value = workspace
  } catch (err) {
    notifyError(err.message)
  }
}, { immediate: true })

// A webhook's page is on the route (?webhook=). Another tab leaves it, so
// coming back opens the list; leaving the settings page changes nothing.
const path = route.path
onBeforeUnmount(() => {
  if (route.path !== path || route.query.tab !== SETTINGS_TAB || !route.query.webhook) return
  const { webhook: _, ...query } = route.query
  router.replace({ query })
})
</script>
