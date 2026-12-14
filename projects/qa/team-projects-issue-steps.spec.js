// Copyright 2026 Contextual, Inc. https://agentrq.com
// This notice may not be modified or removed.
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

import { test, expect } from '../../agentrq/qa/lib/fixtures.js'
import { agentSession, createWorkspace, forkWorkspace, getTask, nextResponse, unique } from '../../agentrq/qa/lib/app.js'
import { signInAs } from '../../agentrq/qa/lib/users.js'

// The steps on one issue: a build task works on it and completes; Ada then
// starts a review on the same issue from Work on it, with instructions. The
// review's body opens with its role line and the instructions, before the
// issue's own brief, and the issue lists both tasks with their roles. Last,
// a fix starts in her fork of the shared workspace, offered under it. A
// sub-issue names its parent by identifier.

const API = '/api/v1'

async function ok(res, what) {
  if (!res.ok()) throw new Error(`${what} answered ${res.status()}: ${await res.text()}`)
  return res.status() === 204 ? null : res.json()
}

const versionOf = async (page, teamId) => (await ok(await page.request.get(`${API}/teams/${teamId}`), 'reading the team')).version
const theme = (page, dark) => page.evaluate((d) => {
  localStorage.setItem('theme', d ? 'dark' : 'light')
  document.documentElement.classList.toggle('dark', d)
}, dark)
// One part of the page, light and dark.
async function shots(page, loc, name) {
  for (const b of await page.getByRole('button', { name: 'Dismiss' }).all()) await b.click().catch(() => {})
  await page.mouse.move(0, 0)
  await page.waitForTimeout(500)
  await loc.screenshot({ path: test.info().outputPath(`${name}-light.png`), animations: 'disabled' })
  await theme(page, true)
  await page.waitForTimeout(250)
  await loc.screenshot({ path: test.info().outputPath(`${name}-dark.png`), animations: 'disabled' })
  await theme(page, false)
}
const REVIEW_LINE = "Role: review. Review the work already done on this issue, its pull request and the tasks before this one; don't redo it."

test('a review runs as a second task on the issue a build worked on, with its role and instructions, and a fix starts in a fork', async ({ browser }) => {
  test.setTimeout(240_000)
  const context = await browser.newContext({ viewport: { width: 1400, height: 900 } })
  const ada = await context.newPage()
  await signInAs(context, { email: `${unique('ada')}@qa.agentrq.local`, name: 'Ada' })

  // A team with its key, Ada's workspace shared with its tasks visible, and
  // a project with an issue.
  const team = await ok(await ada.request.post(`${API}/teams`, { data: { name: 'Steps' } }), 'creating the team')
  const ws = await createWorkspace(ada, unique('agentrq-code'))
  await ok(await ada.request.put(`${API}/workspaces/${ws.id}/shares/${team.id}`, { data: { version: await versionOf(ada, team.id) } }), 'sharing the workspace')
  const created = await ok(await ada.request.post(`${API}/teams/${team.id}/projects`, {
    data: { name: 'Reviews', status: 'ongoing', issueKey: 'STP', teamVersion: await versionOf(ada, team.id) },
  }), 'creating the project')
  const projectId = created.project.id
  const { issue } = await ok(await ada.request.post(`${API}/teams/${team.id}/issues`, {
    data: { projectId, title: 'Login redirect', description: 'Send people back where they were.' },
  }), 'creating the issue')
  expect(issue.identifier).toBe('STP-1')

  // A sub-issue names its parent by identifier.
  await ada.waitForTimeout(1100)
  const sub = await ok(await ada.request.post(`${API}/teams/${team.id}/issues`, { data: { projectId, title: 'Redirect tests', parentId: 'stp-1' } }), 'filing a sub-issue under STP-1')
  expect(sub.issue.parentId).toBe(issue.id)

  // The build, as an old caller starts it: no role. Its agent completes it.
  const build = await ok(await ada.request.post(`${API}/teams/${team.id}/issues/STP-1/work`, { data: { workspaceId: ws.id } }), 'starting the build')
  const bodyOf = async (id) => { const j = await ok(await getTask(ada, ws.id, id), 'reading a task'); return (j.task || j).body }
  const buildBody = await bodyOf(build.task.id)
  expect(buildBody).toMatch(/^Role: build\. Do the work this issue describes\.\n\nSTP-1: Login redirect\n/)
  const agent = await agentSession(ada, ws.id, { client: 'claude-code' })
  await agent('task', { action: 'updateStatus', payload: { taskId: build.task.id, status: 'ongoing' } })
  await agent('task', { action: 'updateStatus', payload: { taskId: build.task.id, status: 'completed' } })

  // Ada starts the review from Work on it: the step's line, the title
  // naming it, and her instructions.
  await ada.goto(`/teams/${team.id}/issues/STP-1`)
  await expect(ada.getByTestId('issue-task-role')).toHaveText(['Build'])
  await ada.getByTestId('issue-header').getByTestId('work-open').click()
  const work = ada.getByTestId('work-modal')
  await expect(work.getByTestId('work-single')).toContainText(ws.name)
  await expect(work.getByTestId('work-role-line')).toHaveText('Role: build. Do the work this issue describes.')
  await work.getByText('Review', { exact: true }).click()
  await expect(work.getByTestId('work-role-line')).toHaveText(REVIEW_LINE)
  await expect(work.getByTestId('work-title')).toHaveValue('Review STP-1 Login redirect')
  await work.getByTestId('work-instructions').fill('Check the redirect keeps the query string.')
  await shots(ada, work, 'work-on-it-review')
  const starting = nextResponse(ada, 'POST', `/teams/${team.id}/issues/${issue.id}/work`)
  await work.getByTestId('work-submit').click()
  const review = await (await starting).json()
  await expect(work).toBeHidden()

  // The issue lists both, the review first, each with its role.
  await expect(ada.getByTestId('issue-task-role')).toHaveText(['Review', 'Build'])
  const reviewBody = await bodyOf(review.task.id)
  expect(reviewBody.startsWith(`${REVIEW_LINE}\n\nCheck the redirect keeps the query string.\n\nSTP-1: Login redirect\n`)).toBe(true)
  expect(reviewBody).toContain('Send people back where they were.')
  const listed = await ok(await ada.request.get(`${API}/teams/${team.id}/issues/STP-1`), 'reading the issue')
  expect(listed.tasks.map((t) => t.role)).toEqual(['review', 'build'])
  await agent('task', { action: 'updateStatus', payload: { taskId: review.task.id, status: 'ongoing' } })
  await agent('task', { action: 'updateStatus', payload: { taskId: review.task.id, status: 'completed' } })
  await expect(ada.getByTestId('issue-task')).toHaveCount(2)
  await shots(ada, ada.getByTestId('issue-working'), 'issue-task-roles')

  // Ada forks the workspace (a fork counts against the workspaces a minute).
  let fork
  for (const deadline = Date.now() + 90_000; !fork;) {
    try {
      fork = await forkWorkspace(ada, ws.id, `${ws.name}-fork001`)
    } catch (err) {
      if (!String(err).includes('429') || Date.now() > deadline) throw err
      await ada.waitForTimeout(5000)
    }
  }

  // Work on it offers the fork under its parent; the fix starts there.
  await ada.reload()
  await ada.getByTestId('issue-header').getByTestId('work-open').click()
  await work.getByTestId('work-workspace').click()
  const options = work.getByTestId('work-workspace-option')
  await expect(options).toHaveText([new RegExp(`^${ws.name}\\s*on this project$`), /^fork001\s*on this project$/])
  await expect(options.nth(1).getByTestId('launch-target-fork')).toBeVisible()
  await options.nth(1).dispatchEvent('mousedown')
  await expect(work.getByTestId('work-workspace')).toHaveValue(fork.name)
  await work.getByText('Fix', { exact: true }).click()
  const fixing = nextResponse(ada, 'POST', `/teams/${team.id}/issues/${issue.id}/work`)
  await work.getByTestId('work-submit').click()
  const fix = await (await fixing).json()
  expect(fix.task.workspaceId).toBe(fork.id)
  await expect(ada.getByTestId('issue-task-role')).toHaveText(['Fix', 'Review', 'Build'])
  await context.close()
})
