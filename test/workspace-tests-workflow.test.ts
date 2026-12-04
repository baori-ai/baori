import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { spawnSync } from 'node:child_process'
import { join } from 'node:path'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'

import { checkNamed, ci, ciJob, ciJobsRunning, jobRuns, RUN_CHECKS } from './ci/checks.js'

const root = fileURLToPath(new URL('..', import.meta.url))
const PARTS = { rest: 'fast', framework: 'framework', view: 'view' } as const
const LIMITS = { fast: 30, framework: 45, view: 30 } as const

void test('AC-61: the workspace suites run in CI on push and pull_request, in the fast, framework and view jobs', () => {
  const { on, permissions } = ci()
  assert.deepEqual(Object.keys(on).sort(), ['pull_request', 'push'])
  assert.deepEqual(permissions, { contents: 'read' })
  assert.deepEqual(ciJobsRunning('workspaces'), ['fast'])
  assert.deepEqual(ciJobsRunning('framework'), ['framework'])
  assert.deepEqual(ciJobsRunning('view'), ['view'])
})

void test('AC-61: the workspace job installs without scripts, builds, then runs its part of the workspace suites on Node 25', () => {
  for (const name of Object.values(PARTS)) {
    const job = ciJob(name)
    const node = job.steps.find((step) => step.uses?.startsWith('actions/setup-node@') === true)
    assert.equal(node?.with?.['node-version'], 25, name)
    const runs = jobRuns(job)
    const order = [
      runs.indexOf('npm ci --ignore-scripts'),
      runs.indexOf('npm run build'),
      runs.findIndex((command) => command.startsWith(RUN_CHECKS)),
    ]
    assert.ok(
      order.every((at) => at >= 0),
      `${name}: ${runs.join('\n')}`,
    )
    assert.deepEqual(
      [...order].sort((x, y) => x - y),
      order,
      name,
    )
  }
  assert.deepEqual(
    ciJobsRunning('tooling'),
    ['tooling'],
    'the tooling tests run in one job of their own',
  )
})

void test('AC-61: a workspace suite that never settles fails by name, and each workspace job stops within its time limit', () => {
  for (const [name, limit] of Object.entries(LIMITS))
    assert.ok(
      (ciJob(name)['timeout-minutes'] ?? Infinity) <= limit,
      `the ${name} job has no limit of ${String(limit)} minutes or less`,
    )
  const view = (
    JSON.parse(readFileSync(join(root, 'packages/view/package.json'), 'utf8')) as {
      scripts: { test: string }
    }
  ).scripts.test
  assert.match(view, /--test --test-timeout=300000 --test-force-exit /)
})

void test('AC-61: the framework, the view and the rest run as three parts, the framework and the view side by side, that leave no workspace out', () => {
  for (const part of Object.keys(PARTS))
    assert.equal(
      checkNamed(part === 'rest' ? 'workspaces' : part).run,
      `node scripts/test-workspaces.mjs ${part}`,
    )
  assert.deepEqual(ciJob('framework').needs, ciJob('view').needs)
  const script = readFileSync(join(root, 'scripts/test-workspaces.mjs'), 'utf8')
  assert.match(script, /part === 'rest' \? all\.filter\(\(one\) => !owned\.includes\(one\)\)/)
  const unknown = spawnSync(process.execPath, [join(root, 'scripts/test-workspaces.mjs'), 'nope'], {
    encoding: 'utf8',
  })
  assert.equal(unknown.status, 2)
  assert.match(unknown.stderr, /Name a part to test: framework, view or rest, not "nope"\./)
})

void test('the workspace job restores the Go cache and builds the guard before the suites, so a dev suite never waits out a cold Go build', () => {
  for (const name of ['framework', 'view']) {
    const job = ciJob(name)
    const go = job.steps.find((step) => step.uses?.startsWith('actions/setup-go@') === true)
    assert.equal(go?.with?.['cache-dependency-path'], 'runtime/go.sum', name)
    const runs = jobRuns(job)
    const warm = runs.indexOf('go build -o "$RUNNER_TEMP/guard" ./cmd/guard')
    assert.ok(warm >= 0, `${name}: the guard is not built before the suites`)
    assert.ok(warm < runs.findIndex((command) => command.startsWith(RUN_CHECKS)), name)
  }
})
