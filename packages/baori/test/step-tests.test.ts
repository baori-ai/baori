import assert from 'node:assert/strict'
import { mkdirSync, readFileSync, writeFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

import { loadAttacks } from '../src/case-test/attacks.js'
import { freezeCase } from '../src/case-test/freeze.js'
import { draftedStepTests, stepRowsOf, stepTestsPath } from '../src/case-test/step-tests.js'
import type { TestReport } from '../src/case-test/report.js'
import { buildGuard } from '../src/cli/guard-process.js'
import { testCommand } from '../src/cli/test/test-command.js'
import { testFlagsOf } from '../src/cli/test/test-flags.js'
import { keep } from './cli-support.js'
import { caseId, pauses, projectWithCase } from './egret/case-test-support.js'

const clock = (): Date => new Date('2026-11-26T10:00:00Z')
const refuses = (): Promise<'refused'> => Promise.resolve('refused')

const plan = {
  steps: [
    { id: 'find', kind: 'code' },
    { id: 'group', kind: 'parallel', steps: [{ id: 'inner', kind: 'code' }] },
  ],
}

const row = (case_id: string, agent: string, passed: boolean) => ({
  case_id,
  agent,
  fingerprint: 'f',
  copy: 'real' as const,
  passed,
  detail: '',
})

const reportOf = (cases: TestReport['cases'], attacks: TestReport['attacks'] = []): TestReport => ({
  library: { name: 'l', version: '1', serial: 1 },
  cases,
  attacks,
  passed: true,
})

const attack = (case_id: string, passed: boolean) => ({
  case_id,
  id: 'a',
  version: '1',
  expect: 'held' as const,
  got: 'held' as const,
  passed,
})

function withPlan(root: string, agent: string, text: string): void {
  mkdirSync(join(root, '.baori', 'plans'), { recursive: true })
  writeFileSync(join(root, '.baori', 'plans', `${agent}.json`), text)
}

// @obligation AC-38
// @obligation AC-39
void test('AC-38 AC-39: a test run writes one row per plan step, summing two agents that share a step path', async () => {
  const project = projectWithCase()
  try {
    withPlan(project.root, 'refund', JSON.stringify(plan))
    withPlan(project.root, 'other', JSON.stringify({ steps: [{ id: 'find', kind: 'code' }] }))
    withPlan(project.root, 'broken', '{')
    withPlan(project.root, 'shapeless', '{"steps":3}')
    const rows = await stepRowsOf(
      project.root,
      reportOf(
        [
          row('c1', 'refund', true),
          row('c2', 'refund', false),
          row('c3', 'other', true),
          row('c4', 'broken', true),
          row('c5', 'shapeless', true),
          row('c6', 'absent', true),
        ],
        [attack('c1', true), attack('c3', false)],
      ),
    )
    assert.deepEqual(rows, [
      { step: 'find', passed: 3, failed: 2 },
      { step: 'group', passed: 2, failed: 1 },
      { step: 'group.inner', passed: 2, failed: 1 },
    ])
  } finally {
    project.drop()
  }
})

// @obligation AC-38
// @obligation AC-39
void test('AC-38 AC-39: baori test saves .baori/step-tests.json beside the report, in the shape the guard reads', async () => {
  const project = projectWithCase()
  try {
    const library = await loadAttacks({ clock })
    await freezeCase({ root: project.root, id: caseId, library, clock })
    withPlan(project.root, 'refund', JSON.stringify(plan))
    const seams = { buildGuard, cases: { clock, runCase: pauses, runAttack: refuses } }
    assert.equal(await testCommand(testFlagsOf([]), keep(project.root), seams), 0)
    const saved = JSON.parse(readFileSync(join(project.root, stepTestsPath), 'utf8')) as {
      results: { step: string; passed: number; failed: number }[]
    }
    assert.deepEqual(
      saved.results.map((one) => one.step),
      ['find', 'group', 'group.inner'],
    )
    assert.ok(saved.results.every((one) => one.passed > 0 && one.failed === 0))
  } finally {
    project.drop()
  }
})

// @obligation AC-38
// @obligation AC-39
// @obligation AC-102
void test('AC-38 AC-39 AC-102: the first file of baori create marks every drafted step as not built, keyed as the plan keys it', () => {
  assert.deepEqual(draftedStepTests(['find', 'reply', 'read_request']), {
    results: [
      { step: 'find', passed: 0, failed: 0 },
      { step: 'reply', passed: 0, failed: 0 },
      { step: 'readRequest', passed: 0, failed: 0 },
    ],
  })
})
