import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { spawnSync } from 'node:child_process'
import { join } from 'node:path'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'

import { parse } from 'yaml'

const root = fileURLToPath(new URL('..', import.meta.url))
const FILE = '.github/workflows/workspace-tests.yml'

interface Step {
  readonly uses?: string
  readonly run?: string
  readonly with?: Record<string, unknown>
}

interface Workflow {
  readonly on: Record<string, unknown>
  readonly permissions: Record<string, string>
  readonly jobs: Record<
    string,
    { steps: Step[]; 'timeout-minutes'?: number; strategy?: { matrix?: { part?: string[] } } }
  >
}

const workflow = (): Workflow => parse(readFileSync(join(root, FILE), 'utf8')) as Workflow

void test('AC-61: the workspace suites run in CI on push and pull_request, in one job', () => {
  const { on, jobs, permissions } = workflow()
  assert.deepEqual(Object.keys(on).sort(), ['pull_request', 'push'])
  assert.deepEqual(permissions, { contents: 'read' })
  assert.equal(Object.keys(jobs).length, 1)
})

void test('AC-61: the workspace job installs without scripts, builds, then runs its part of the workspace suites on Node 26, whose coverage does not count import lines as unrun', () => {
  const steps = Object.values(workflow().jobs).flatMap(({ steps: each }) => each)
  const node = steps.find((step) => step.uses?.startsWith('actions/setup-node@') === true)
  assert.equal(node?.with?.['node-version'], 26)
  const runs = steps.flatMap((step) => (step.run === undefined ? [] : [step.run]))
  const order = [
    'npm ci --ignore-scripts',
    'npm run build',
    'node scripts/test-workspaces.mjs ${{ matrix.part }}',
  ].map((command) => runs.indexOf(command))
  assert.ok(
    order.every((at) => at >= 0),
    runs.join('\n'),
  )
  assert.deepEqual(
    [...order].sort((a, b) => a - b),
    order,
  )
  assert.ok(runs.every((command) => !command.includes('test:tooling')))
})

void test('AC-61: a workspace suite that never settles fails by name, and the job stops within half an hour', () => {
  for (const job of Object.values(workflow().jobs))
    assert.ok(
      (job['timeout-minutes'] ?? Infinity) <= 30,
      'the job has no limit of 30 minutes or less',
    )
  const view = (
    JSON.parse(readFileSync(join(root, 'packages/view/package.json'), 'utf8')) as {
      scripts: { test: string }
    }
  ).scripts.test
  assert.match(view, /--test --test-timeout=300000 --test-force-exit /)
})

void test('AC-61: the framework, the view and the rest run as three parallel parts that leave no workspace out', () => {
  const [job] = Object.values(workflow().jobs)
  assert.deepEqual(job?.strategy?.matrix?.part, ['framework', 'view', 'rest'])
  const script = readFileSync(join(root, 'scripts/test-workspaces.mjs'), 'utf8')
  assert.match(script, /part === 'rest' \? all\.filter\(\(one\) => !owned\.includes\(one\)\)/)
  const unknown = spawnSync(process.execPath, [join(root, 'scripts/test-workspaces.mjs'), 'nope'], {
    encoding: 'utf8',
  })
  assert.equal(unknown.status, 2)
  assert.match(unknown.stderr, /Name a part to test: framework, view or rest, not "nope"\./)
})

void test('the workspace job restores the Go cache and builds the guard before the suites, so a dev suite never waits out a cold Go build', () => {
  const steps = Object.values(workflow().jobs).flatMap(({ steps: each }) => each)
  const go = steps.find((step) => step.uses?.startsWith('actions/setup-go@') === true)
  assert.equal(go?.with?.['cache-dependency-path'], 'runtime/go.sum')
  const runs = steps.flatMap((step) => (step.run === undefined ? [] : [step.run]))
  const warm = runs.indexOf('go build -o /dev/null ./cmd/guard')
  assert.ok(warm >= 0, 'the guard is not built before the suites')
  assert.ok(warm < runs.indexOf('node scripts/test-workspaces.mjs ${{ matrix.part }}'))
})
