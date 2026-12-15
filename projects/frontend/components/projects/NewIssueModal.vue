<!--
  Copyright 2026 Contextual, Inc. https://agentrq.com
  This notice may not be modified or removed.
  SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
-->

<!-- A new issue: its title first, with the focus, then its description, and
     where it goes and who has it. It starts in the project (and under the
     parent) it was asked from; choosing another project offers that
     project's milestones and issues. Enter in the title creates it. A
     reached cap or the creation limit is said in the server's words, which
     name it, and what was typed stays for another try.

     Where the local title model runs (never on a phone), the sparkle names
     it from the description, and a title left empty is named that way as it
     is created: the server always gets a title. -->
<template>
  <ModalShell :show="show" title="New issue" as="form" large anchored data-test="new-issue-modal" @close="emit('close')" @submit="submit">
    <template #icon>
      <StatusIcon status="backlog" class="!w-5 !h-5" />
    </template>

    <div class="space-y-5 text-gray-800 dark:text-zinc-200">
      <FormField label="Title" :required="!autoTitle.isSupported">
        <template #default="f">
          <div class="relative">
            <input :id="f.id" ref="titleInput" v-model="title" type="text" maxlength="255" data-test="issue-title-input" :placeholder="titlePlaceholder"
                   :class="[fieldClass(false), canName ? 'pr-10' : '']" autocomplete="off" @input="autoTitle.markOverridden" />
            <button v-if="canName" type="button" :disabled="naming" aria-label="Generate title from description" data-test="issue-title-generate"
                    class="absolute right-2 top-1/2 -translate-y-1/2 p-1.5 rounded-md text-gray-400 dark:text-zinc-500 hover:bg-gray-100 dark:hover:bg-zinc-800 hover:text-sky-600 dark:hover:text-sky-400 transition-colors"
                    @mouseenter="tooltip.show($event, sparkleTip, 'top')" @mouseleave="tooltip.hide()" @click="tooltip.hide(); autoTitle.generateTitle()">
              <svg v-if="naming" class="w-4 h-4 animate-spin" fill="none" viewBox="0 0 24 24" stroke="currentColor" stroke-width="2" aria-hidden="true" data-test="issue-title-generating"><circle class="opacity-25" cx="12" cy="12" r="10" stroke="currentColor" stroke-width="4"></circle><path class="opacity-75" fill="currentColor" d="M4 12a8 8 0 018-8V0C5.373 0 0 5.373 0 12h4z"></path></svg>
              <svg v-else class="w-4 h-4" fill="none" viewBox="0 0 24 24" stroke="currentColor" stroke-width="2" aria-hidden="true"><path stroke-linecap="round" stroke-linejoin="round" d="M9.813 15.904L9 21l-.813-5.096L3 15l5.188-.813L9 9l.813 5.187L15 15l-5.187.813zM19.071 4.929l-.571 3.571-3.571.571 3.571.571.571 3.571.571-3.571 3.571-.571-3.571-.571-.571-3.571z" /></svg>
            </button>
          </div>
        </template>
      </FormField>

      <FormField label="Description" optional>
        <template #default="f">
          <textarea :id="f.id" v-model="description" rows="5" data-test="issue-description-input" placeholder="Markdown"
                    :class="['resize-y min-h-24', fieldClass(false)]" @keydown.enter.ctrl.prevent="submit" @keydown.enter.meta.prevent="submit"></textarea>
        </template>
      </FormField>

      <div class="grid grid-cols-2 lg:grid-cols-3 gap-4">
        <div class="col-span-2 lg:col-span-1">
          <span :class="LABEL" class="mb-1.5">Project</span>
          <PropertyMenu v-model="projectId" :options="projectOptions" field filterable search-label="Search projects" aria-label="Project" placeholder="Choose a project" data-test="issue-project">
            <template #icon="{ option }"><ProjectIcon v-if="option" :icon="option.icon" :color="option.color" /></template>
          </PropertyMenu>
        </div>
        <div>
          <span :class="LABEL" class="mb-1.5">Milestone</span>
          <PropertyMenu v-model="milestoneId" :options="milestoneOptions" field filterable search-label="Search milestones" aria-label="Milestone" placeholder="No milestone" data-test="issue-milestone">
            <template #icon="{ option }"><MilestoneIcon v-if="option?.value" /></template>
          </PropertyMenu>
        </div>
        <div>
          <span :class="LABEL" class="mb-1.5">Parent</span>
          <PropertyMenu v-model="parentId" :options="parentOptions" field filterable search-label="Search issues" aria-label="Parent" placeholder="No parent" data-test="issue-parent">
            <template #icon="{ option }"><StatusIcon v-if="option?.status" :status="option.status" /></template>
          </PropertyMenu>
        </div>
        <div>
          <span :class="LABEL" class="mb-1.5">Priority</span>
          <PropertyMenu v-model="priority" :options="PRIORITIES" field filterable search-label="Search priorities" aria-label="Priority" data-test="issue-priority">
            <template #icon="{ option }"><PriorityIcon v-if="option" :priority="option.value" /></template>
          </PropertyMenu>
        </div>
        <div>
          <span :class="LABEL" class="mb-1.5">Assignee</span>
          <PropertyMenu v-model="assignee" :options="assignees" field filterable search-label="Search members" aria-label="Assignee" placeholder="Unassigned" data-test="issue-assignee">
            <template #icon="{ option }"><OwnerAvatar v-if="option?.owner" :owner="option.owner" size="sm" /></template>
          </PropertyMenu>
        </div>
      </div>

      <FieldError v-if="error" :message="error" data-test="issue-create-error" />
    </div>

    <template #footer>
      <button type="button" :class="SECONDARY_BUTTON" @click="emit('close')">Cancel</button>
      <button type="submit" :class="PRIMARY_BUTTON" :disabled="!canCreate || busy" data-test="issue-create">{{ naming && busy ? 'Naming…' : 'Create issue' }}</button>
    </template>
  </ModalShell>
</template>

<script setup>
import { computed, nextTick, reactive, ref, watch } from 'vue';
import FieldError from '../../../../agentrq/frontend/src/components/FieldError.vue';
import FormField from '../../../../agentrq/frontend/src/components/FormField.vue';
import ModalShell from '../../../../agentrq/frontend/src/components/ModalShell.vue';
import OwnerAvatar from '../../../../agentrq/frontend/src/components/OwnerAvatar.vue';
import MilestoneIcon from './MilestoneIcon.vue';
import PriorityIcon from './PriorityIcon.vue';
import ProjectIcon from './ProjectIcon.vue';
import PropertyMenu from './PropertyMenu.vue';
import StatusIcon from './StatusIcon.vue';
import * as api from '../../api';
import { useAutoTitle } from '../../../../agentrq/frontend/src/composables/useAutoTitle';
import { useTooltipStore } from '../../../../agentrq/frontend/src/stores/tooltipStore';
import { LABEL, PRIMARY_BUTTON, SECONDARY_BUTTON, fieldClass } from '../../../../agentrq/frontend/src/utils/formStyles';
import { PRIORITIES } from '../../utils/projects';
import { issueProblem, loadAllIssues } from '../../composables/useIssues';
import { loadAllProjects } from '../../composables/useProjects';

const props = defineProps({
  show: Boolean,
  teamId: { type: String, required: true },
  // Where it starts: the project, and the parent for a sub-issue.
  projectId: { type: String, default: '' },
  parentId: { type: String, default: '' },
  members: { type: Array, default: () => [] },
});
// created: the new issue's detail.
const emit = defineEmits(['close', 'created']);

const titleInput = ref(null);
const title = ref('');
const description = ref('');
const projectId = ref('');
const milestoneId = ref('');
const parentId = ref('');
const priority = ref('none');
const assignee = ref('');
const busy = ref(false);
const error = ref('');
const projects = ref([]);
const milestones = ref([]);
const parents = ref([]);
// The project the dialog last opened on, until someone picks another.
let seeded = null;

const projectOptions = computed(() => projects.value.map((p) => ({ value: p.id, label: p.name, icon: p.icon, color: p.color })));
const milestoneOptions = computed(() => [{ value: '', label: 'No milestone' }, ...milestones.value.map((m) => ({ value: m.id, label: m.name }))]);
const parentOptions = computed(() => [{ value: '', label: 'No parent' },
  ...parents.value.map((i) => ({ value: i.id, label: `${i.identifier} ${i.title}`, status: i.status }))]);
const assignees = computed(() => [{ value: '', label: 'Unassigned' }, ...props.members.map((m) => ({ value: m.userId, label: m.name || m.email, owner: m }))]);
// The local title model: the sparkle, and the name of an issue left untitled.
const autoTitle = reactive(useAutoTitle(description, title));
const tooltip = useTooltipStore();
const naming = computed(() => autoTitle.isGenerating);
// Five characters, the least the model names from.
const canName = computed(() => autoTitle.isSupported && description.value.trim().length >= 5);
const sparkleTip = computed(() => (autoTitle.isModelLoading ? `Loading model… ${autoTitle.modelProgress}%` : 'Generate title from description'));
const titlePlaceholder = computed(() => {
  if (naming.value) return 'Generating title…';
  return autoTitle.isSupported ? 'What needs doing, or leave it to the description' : 'What needs doing';
});
const canCreate = computed(() => (!!title.value.trim() || canName.value) && !!projectId.value);

watch(() => props.show, async (open) => {
  if (!open) return;
  title.value = ''; description.value = ''; priority.value = 'none'; assignee.value = ''; error.value = '';
  seeded = props.projectId;
  projectId.value = props.projectId;
  parentId.value = props.parentId;
  milestoneId.value = '';
  await nextTick();
  titleInput.value?.focus();
  // Archived projects take no new issues.
  loadAllProjects(api, props.teamId)
    .then(({ projects: all }) => { projects.value = all.filter((p) => p.status !== 'archived'); })
    .catch((err) => { error.value = issueProblem(err); });
  loadParts(projectId.value);
}, { immediate: true });

// Another project: its own milestones and top-level issues, and what was
// picked of the last one cleared.
watch(projectId, (id) => {
  // Opening sets the project it was asked from, and its parts are read there.
  if (!props.show || id === seeded) return;
  seeded = null;
  milestoneId.value = '';
  parentId.value = '';
  loadParts(id);
});

let asked = 0;
async function loadParts(id) {
  const mine = ++asked;
  milestones.value = [];
  parents.value = [];
  if (!id) return;
  try {
    const [detail, top] = await Promise.all([
      api.getProject(props.teamId, id),
      loadAllIssues(api, props.teamId, { project: id, parent: 'none' }),
    ]);
    if (mine !== asked) return;
    milestones.value = detail.milestones || [];
    parents.value = top;
  } catch (err) {
    if (mine === asked) error.value = issueProblem(err);
  }
}

// Resolves once the model has answered, whatever it said. Only asked while
// it runs: canCreate lets an untitled issue through only when it can be named.
const named = () => new Promise((resolve) => {
  const stop = watch(naming, () => {
    stop();
    resolve();
  });
});

async function submit() {
  if (!canCreate.value || busy.value) return;
  busy.value = true;
  error.value = '';
  try {
    if (!title.value.trim()) {
      if (!naming.value) autoTitle.generateTitle();
      await named();
      // Closed while it was named: nothing to create.
      if (!props.show) return;
      if (!title.value.trim()) {
        error.value = 'No title came from the description: give it one.';
        titleInput.value?.focus();
        return;
      }
    }
    emit('created', await api.createIssue(props.teamId, {
      projectId: projectId.value, title: title.value.trim(), description: description.value, priority: priority.value,
      milestoneId: milestoneId.value, parentId: parentId.value, assigneeUserId: assignee.value,
    }));
  } catch (err) {
    error.value = issueProblem(err);
  } finally {
    busy.value = false;
  }
}
</script>
