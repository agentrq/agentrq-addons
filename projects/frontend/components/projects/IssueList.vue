<!--
  Copyright 2026 Contextual, Inc. https://agentrq.com
  This notice may not be modified or removed.
  SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
-->

<!-- Issues grouped by status, in the order work moves through them, or with
     `by="milestone"` by milestone: in the milestones' order, each with its
     progress, and No milestone last; inside one, rows go by status. An empty
     group is not shown; Completed and Rejected start folded, with their
     counts, since they only grow. Sub-issues sit under their parent.
     Keys: ↑ ↓ (or j k) walk the rows, Home End jump, Enter opens one, Esc
     leaves the list. A row a live update moves keeps the focus, and the
     times count on by the minute. -->
<template>
  <div ref="root" class="space-y-5" data-test="issue-list" @keydown="onKeydown">
    <section v-for="g in groups" :key="g.key" :data-test="`issue-group-${g.key}`" :aria-labelledby="`${uid}-${g.key}`">
      <div class="flex items-center gap-3 min-w-0">
        <button :id="`${uid}-${g.key}`" type="button" data-test="issue-group-toggle"
                class="flex items-center gap-2 h-8 px-2 min-w-0 rounded-md text-xs text-gray-800 dark:text-zinc-200 hover:bg-gray-50 dark:hover:bg-zinc-800/40 outline-none focus-visible:bg-gray-100 dark:focus-visible:bg-zinc-800/60"
                :aria-expanded="folded[g.key] ? 'false' : 'true'" @click="folded[g.key] = !folded[g.key]">
          <svg class="w-3 h-3 shrink-0 text-gray-400 dark:text-zinc-500 transition-transform" :class="folded[g.key] ? '-rotate-90' : ''" fill="none" viewBox="0 0 24 24" stroke="currentColor" stroke-width="2.5" aria-hidden="true"><path stroke-linecap="round" stroke-linejoin="round" d="M19 9l-7 7-7-7" /></svg>
          <StatusIcon v-if="g.status" :status="g.status" />
          <!-- A milestone's pennant, filled once it is reached; No milestone keeps the slot empty. -->
          <ProjectMark v-else-if="g.milestone" name="milestone" :size="14" :full="reached(g.milestone)" class="w-3.5 h-3.5 shrink-0"
                       :class="reached(g.milestone) ? 'text-gray-500 dark:text-[#aec477]' : 'text-gray-400 dark:text-zinc-500'" />
          <span v-else class="w-3.5 h-3.5 shrink-0" aria-hidden="true"></span>
          <span class="font-semibold truncate [text-box:trim-both_cap_alphabetic] py-1 -my-1" :title="g.milestone?.name || null" data-test="issue-group-name">{{ g.label }}</span>
          <span class="text-gray-400 dark:text-zinc-500 tabular-nums [text-box:trim-both_cap_alphabetic]" data-test="issue-group-count">{{ g.rows.length }}</span>
        </button>
        <!-- The milestone's own progress, every issue in it counted, as its Overview row shows. -->
        <span v-if="by === 'milestone'" class="ml-auto w-28 @min-[48rem]:w-44 shrink-0 pr-2" data-test="issue-group-progress">
          <ProgressMeter v-if="g.milestone" :done="g.milestone.done || 0" :total="g.milestone.total || 0" />
        </span>
      </div>
      <div v-if="!folded[g.key]" class="mt-0.5">
        <IssueRow v-for="r in g.rows" :key="r.issue.id" :issue="r.issue" :depth="r.depth" :to="linkOf ? linkOf(r.issue) : ''" :now="now ?? tick" :data-focus-key="r.issue.id" :in-milestone="by === 'milestone'"
                  @open="emit('open', $event)" />
      </div>
    </section>
    <div v-if="!groups.length" class="px-2 py-10 flex flex-col items-center text-center" data-test="issue-list-empty">
      <ProjectMark name="no-issues" :size="48" class="w-12 h-12 text-gray-300 dark:text-zinc-600" />
      <p class="mt-3 text-[12px] text-gray-500 dark:text-zinc-400">{{ emptyText }}</p>
    </div>
  </div>
</template>

<script setup>
import { computed, onBeforeUnmount, reactive, ref, useId } from 'vue';
import IssueRow from './IssueRow.vue';
import ProgressMeter from './ProgressMeter.vue';
import ProjectMark from './ProjectMark.vue';
import StatusIcon from './StatusIcon.vue';
import { ISSUE_STATUSES, issueStatusLabel, nestIssues } from '../../utils/projects';
import { useFocusFollows } from '../../composables/useFocusFollows';

const props = defineProps({
  // IssueRow[] (utils/projects.js), already filtered.
  issues: { type: Array, default: () => [] },
  // issue => a router location, so rows are links; none: they emit `open`.
  linkOf: { type: Function, default: null },
  emptyText: { type: String, default: 'No issues match.' },
  // "now", for tests and a frozen screen; none: the clock, a tick a minute.
  now: { type: Number, default: undefined },
  // 'status', or 'milestone': one group a milestone of `milestones`.
  by: { type: String, default: 'status' },
  // The project's milestones, [{ id, name, sortOrder, done, total }].
  milestones: { type: Array, default: () => [] },
});
const emit = defineEmits(['open']);

const uid = useId();
const root = ref(null);
useFocusFollows(root);
const tick = ref(Date.now());
const timer = setInterval(() => { tick.value = Date.now(); }, 60_000);
onBeforeUnmount(() => clearInterval(timer));
const folded = reactive({ completed: true, rejected: true });
// A status this build does not know yet goes last, as it came.
const statusOrder = (issues) => {
  const known = ISSUE_STATUSES.map((s) => s.value);
  return [...known, ...[...new Set(issues.map((i) => i.status))].filter((s) => !known.includes(s))];
};
// One milestone's rows: each parent with its sub-issues under it, whatever
// their statuses, the parents going by status.
const byStatus = (issues) => {
  const order = statusOrder(issues);
  const blocks = [];
  for (const r of nestIssues(issues)) {
    if (r.depth) blocks.at(-1).push(r);
    else blocks.push([r]);
  }
  return blocks.sort((a, b) => order.indexOf(a[0].issue.status) - order.indexOf(b[0].issue.status)).flat();
};
const reached = (m) => !!m.done && m.done === m.total;
// By milestone, in their order; an issue on a milestone not here (one just
// deleted) goes with No milestone, which comes last.
const byMilestone = () => {
  const ms = [...props.milestones].sort((a, b) => (a.sortOrder || 0) - (b.sortOrder || 0));
  const known = new Set(ms.map((m) => m.id));
  return [
    ...ms.map((m) => ({ key: m.id, label: m.name, milestone: m, rows: byStatus(props.issues.filter((i) => i.milestoneId === m.id)) })),
    { key: 'none', label: 'No milestone', milestone: null, rows: byStatus(props.issues.filter((i) => !known.has(i.milestoneId))) },
  ];
};
const groups = computed(() => (props.by === 'milestone'
  ? byMilestone()
  : statusOrder(props.issues).map((status) => ({ key: status, status, label: issueStatusLabel(status), rows: nestIssues(props.issues.filter((i) => i.status === status)) }))
).filter((g) => g.rows.length));

const MOVES = { ArrowDown: 1, j: 1, ArrowUp: -1, k: -1 };

function onKeydown(e) {
  if (e.altKey || e.ctrlKey || e.metaKey) return;
  const rows = [...e.currentTarget.querySelectorAll('[data-row]')];
  const at = rows.indexOf(document.activeElement);
  if (e.key === 'Escape') {
    if (at >= 0) rows[at].blur();
    return;
  }
  let next = -1;
  if (e.key in MOVES) next = at < 0 ? 0 : Math.min(rows.length - 1, Math.max(0, at + MOVES[e.key]));
  else if (e.key === 'Home' && at >= 0) next = 0;
  else if (e.key === 'End' && at >= 0) next = rows.length - 1;
  if (next < 0 || !rows[next]) return;
  e.preventDefault();
  rows[next].focus();
}
</script>
