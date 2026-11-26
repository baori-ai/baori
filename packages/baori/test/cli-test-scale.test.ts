import assert from 'node:assert/strict'
import { mkdirSync, writeFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

import { main } from '../src/cli/main.js'
import {
  anyFailed,
  deferredLines,
  reportLines,
  reportOf,
  type ScaleReport,
} from '../src/cli/test/scale-checks.js'
import { scaleArgs } from '../src/cli/test/scale-run.js'
import { testCommand, testFlagsOf } from '../src/cli/test/test-command.js'
import { copyOf, keep } from './cli-support.js'

const fakeGuard = (): Promise<string> => Promise.resolve('/no/guard')

const passed = (agent: string): ScaleReport => ({
  agent,
  checks: [
    { acceptance: '4', status: 'pass', reason: 'lanes shuffled match the in-order result in 2s' },
    { acceptance: '8', status: 'skipped', reason: 'proved elsewhere' },
  ],
  warnings: ['step made/s1/fetch ran near its ceiling, which cannot be sliced'],
})

async function inShop(body: (root: string) => Promise<void>): Promise<void> {
  const copy = copyOf('cli-shop')
  try {
    await body(copy.root)
  } finally {
    copy.drop()
  }
}

void test('AC-39: baori test refuses a flag it does not know and reads --scale', async () => {
  const io = keep(process.cwd())
  assert.equal(await main(['test', '--fast'], io), 1)
  assert.match(io.errors.join('\n'), /baori test has no --fast\. Run baori test/)
  assert.deepEqual(testFlagsOf(['--scale']), { scale: true, madeUp: false, json: false })
})

void test('AC-18: baori test --scale reports each acceptance test per agent and lists the deferred ones', () =>
  inShop(async (root) => {
    mkdirSync(join(root, 'scale'))
    writeFileSync(join(root, 'scale', 'alpha.json'), '{"input":{}}')
    const asked: string[] = []
    const io = keep(root)
    const code = await testCommand({ scale: true, madeUp: false, json: false }, io, {
      buildGuard: fakeGuard,
      runScale: (run) => {
        asked.push(run.agent)
        assert.ok(run.worker.startsWith('http://'))
        return Promise.resolve(passed(run.agent))
      },
    })
    assert.equal(code, 0)
    assert.deepEqual(asked, ['alpha'])
    assert.ok(
      io.lines.includes('alpha: acceptance 4 pass: lanes shuffled match the in-order result in 2s'),
    )
    assert.ok(io.lines.includes('alpha: acceptance 8 skipped: proved elsewhere'))
    assert.ok(io.lines.some((line) => line.startsWith('alpha: warning: step made/s1/fetch')))
    assert.ok(
      io.lines.some((line) =>
        line.startsWith('acceptance 19 skipped, it needs more than one server'),
      ),
    )
  }))

void test('AC-18 AC-28: a failed check makes the exit code non-zero, a warning never does', () =>
  inShop(async (root) => {
    mkdirSync(join(root, 'scale'))
    writeFileSync(join(root, 'scale', 'alpha.json'), '{}')
    const failing: ScaleReport = {
      agent: 'alpha',
      checks: [{ acceptance: '16', status: 'fail', reason: 'repeated action at made/s1/create' }],
      warnings: [],
    }
    const code = await testCommand({ scale: true, madeUp: false, json: false }, keep(root), {
      buildGuard: fakeGuard,
      runScale: () => Promise.resolve(failing),
    })
    assert.equal(code, 1)
    assert.equal(anyFailed([passed('alpha')]), false)
  }))

void test('AC-18: a project with no scale file is told to add one', () =>
  inShop(async (root) => {
    const io = keep(root)
    assert.equal(
      await testCommand({ scale: true, madeUp: false, json: false }, io, { buildGuard: fakeGuard }),
      1,
    )
    assert.match(io.errors.join('\n'), /found no scale\/<agent>\.json/)
  }))

void test('AC-17: guard scale runs in fakes mode with tiny pages, and a report it did not print fails', () => {
  const args = scaleArgs({
    binary: 'g',
    root: '/p',
    worker: 'http://w',
    agent: 'orders',
    file: '/p/s.json',
  })
  assert.deepEqual(args.slice(0, 1), ['scale'])
  assert.ok(
    args.includes('--mode=fakes') &&
      args.includes('--page-size=2') &&
      args.includes('--agent=orders'),
  )
  const broken = reportOf('orders', 'guard scale: no plan of agent orders')
  const [first] = broken.checks
  assert.equal(first?.status, 'fail')
  assert.match(first.reason, /no plan of agent orders/)
  assert.deepEqual(reportOf('orders', '{"agent":"orders","checks":[]}').warnings, [])
  assert.equal(reportLines(passed('a')).length, 3)
  assert.equal(deferredLines().length, 2)
})

void test('AC-17: a report that parses with no checks and one that does not parse both fail acceptance 4', () => {
  for (const printed of ['{"agent":"orders"}', 'not json']) {
    const [first] = reportOf('orders', printed).checks
    assert.equal(first?.acceptance, '4')
    assert.equal(first.status, 'fail')
    assert.match(first.reason, /guard scale gave no report/)
  }
})
