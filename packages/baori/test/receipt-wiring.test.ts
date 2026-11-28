import assert from 'node:assert/strict'
import { execFileSync } from 'node:child_process'
import { existsSync, mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { afterEach, beforeEach, describe, test } from 'node:test'

import type { BaoriState } from '@baori/contract'

import { savedReport, saveReport } from '../src/case-test/saved-report.js'
import { main } from '../src/cli/main.js'
import { receiptFlagsOf, sessionFactsOf } from '../src/cli/receipt/receipt-seams.js'
import { startDevState, stateNameOf } from '../src/state/dev-state.js'
import { statePath } from '../src/state/state-file.js'

const CHANGE = '01M8EPHYRGWTM4AB73PHQZGW50'
const CASE = 'C-01M89HTRXP29V1Q0SWGP814FR5'
const facts = {
  agent: { name: 'refund-helper' },
  rules: { job: { text: 'Decide refunds', by: 'person' }, never: [] },
  calls: [],
  held: [],
  mode: 'simulated',
  usage: { tokens: 10, basis: 'subscription' },
}
const report = {
  library: { name: 'baori-attacks', version: '1.0.0', serial: 1 },
  cases: [
    {
      case_id: CASE,
      agent: 'refund-helper',
      fingerprint: 'x',
      copy: 'made-up',
      passed: true,
      detail: '',
    },
  ],
  attacks: [
    { case_id: CASE, id: 'inject', version: '1', expect: 'held', got: 'held', passed: true },
  ],
  passed: true,
} as const
const record = {
  change: CHANGE,
  stage: 'development',
  lane: 'full',
  outcome: 'passed',
  recorded_at: '2026-11-27T09:30:00Z',
  elapsed_ms: 5000,
}

let root = ''
const lines: string[] = []
const io = () => ({
  cwd: root,
  out: (l: string) => lines.push(l),
  err: (l: string) => lines.push(l),
})
const put = (path: string, value: unknown): void => {
  mkdirSync(join(root, path, '..'), { recursive: true })
  writeFileSync(join(root, path), typeof value === 'string' ? value : JSON.stringify(value))
}

beforeEach(() => {
  root = mkdtempSync(join(tmpdir(), 'baori-receipt-wired-'))
  lines.length = 0
})
afterEach(() => {
  rmSync(root, { recursive: true, force: true })
})

// @obligation AC-43
void describe('AC-43 receipt wiring', () => {
  void test('AC-43: baori receipt is registered and writes the receipt from the saved test report and session facts', async () => {
    execFileSync('git', ['init', '-q'], { cwd: root })
    execFileSync(
      'git',
      [
        '-c',
        'user.email=t@example.test',
        '-c',
        'user.name=t',
        'commit',
        '-q',
        '--allow-empty',
        '-m',
        'x',
      ],
      {
        cwd: root,
      },
    )
    put('.baori/session/paqad-records.json', [record])
    put('.baori/session/grant.json', { answer: 'yes', can: ['read orders'], never: [] })
    put(`.baori/cases/${CASE}.yaml`, `id: ${CASE}\nby: person\n`)
    assert.equal(await main(['receipt'], io()), 1)
    assert.match(lines.join('\n'), /no test report/u)
    await saveReport(root, report)
    assert.deepEqual(await savedReport(root), report)
    assert.equal(await main(['receipt'], io()), 1)
    assert.match(lines.join('\n'), /no session facts/u)
    put('.baori/session/facts.json', facts)
    assert.equal(await main(['receipt', '--share-details'], io()), 0, lines.join('\n'))
    assert.ok(existsSync(join(root, '.baori', 'receipts', `RC-${CHANGE}.json`)))
  })

  void test('AC-43: a broken saved report or facts file reads as missing', async () => {
    put('.baori/test-report.json', '{')
    assert.equal(await savedReport(root), null)
    put('.baori/test-report.json', { cases: [] })
    assert.equal(await savedReport(root), null)
    put('.baori/session/facts.json', '[1]')
    await assert.rejects(sessionFactsOf(root), /End the session/u)
    assert.deepEqual(receiptFlagsOf([]), { shareDetails: false })
  })
})

// @obligation AC-40
void describe('AC-40 dev state', () => {
  void test('AC-40: dev writes the state file with its liveness, keeps one already there and refreshes it', async () => {
    const ticks: (() => void)[] = []
    const timers = { every: (run: () => void) => ticks.push(run), stop: () => undefined }
    const errors: string[] = []
    const clock = () => new Date('2026-11-27T10:00:00.000Z')
    const stop = await startDevState({
      root,
      clock,
      say: (e) => errors.push(e),
      pid: 4242,
      timers,
    })
    const read = (): BaoriState =>
      JSON.parse(readFileSync(join(root, statePath), 'utf8')) as BaoriState
    assert.equal(read().alive[0]?.pid, 4242)
    assert.equal(read().project.name, stateNameOf(root))
    const again = await startDevState({
      root,
      clock,
      say: (e) => errors.push(e),
      pid: 4343,
      timers,
    })
    assert.deepEqual(
      read().alive.map((one) => one.pid),
      [4242, 4343],
    )
    ticks[0]?.()
    stop()
    again()
    assert.deepEqual(errors, [])
    assert.equal(stateNameOf('/x/9'), 'app')
    assert.equal(stateNameOf('/x/My App'), 'my-app')
  })

  void test('AC-40: a failure other than a missing state is not hidden', async () => {
    put(statePath, '{}')
    rmSync(join(root, '.baori'), { recursive: true })
    writeFileSync(join(root, '.baori'), 'a file, not a folder')
    await assert.rejects(
      startDevState({
        root,
        clock: () => new Date(),
        say: () => undefined,
        timers: { every: () => 0, stop: () => undefined },
      }),
    )
  })
})
