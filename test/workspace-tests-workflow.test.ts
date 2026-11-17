import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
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
  readonly jobs: Record<string, { steps: Step[] }>
}

const workflow = (): Workflow => parse(readFileSync(join(root, FILE), 'utf8')) as Workflow

void test('AC-61: the workspace suites run in CI on push and pull_request, in one job', () => {
  const { on, jobs, permissions } = workflow()
  assert.deepEqual(Object.keys(on).sort(), ['pull_request', 'push'])
  assert.deepEqual(permissions, { contents: 'read' })
  assert.equal(Object.keys(jobs).length, 1)
})

void test('AC-61: the workspace job installs without scripts, builds, then runs every workspace suite on Node 25', () => {
  const steps = Object.values(workflow().jobs).flatMap(({ steps: each }) => each)
  const node = steps.find((step) => step.uses?.startsWith('actions/setup-node@') === true)
  assert.equal(node?.with?.['node-version'], 25)
  const runs = steps.flatMap((step) => (step.run === undefined ? [] : [step.run]))
  const order = [
    'npm ci --ignore-scripts',
    'npm run build',
    'npm run test --workspaces --if-present',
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
