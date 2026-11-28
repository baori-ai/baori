import assert from 'node:assert/strict'
import { existsSync, mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { afterEach, beforeEach, describe, test } from 'node:test'

import { checkReceipt, type Receipt } from '@baori/contract'

import { previewCommand } from '../src/cli/preview/preview-command.js'
import { receiptCommand, type ReceiptSeams } from '../src/cli/receipt/receipt-command.js'
import type { SessionFacts } from '../src/receipt/build.js'
import { cappedGrant, cappedHeld, resultOf } from '../src/receipt/rules.js'
import { fileReceiptSources } from '../src/receipt/sources.js'
import type { TestReport } from '../src/case-test/report.js'

const CHANGE = '01M8EPHYRGWTM4AB73PHQZGW50'
const CASE = 'C-01M89HTRXP29V1Q0SWGP814FR5'
const facts: SessionFacts = {
  agent: { name: 'refund-helper' },
  rules: {
    job: { text: 'Decide refunds', by: 'person' },
    never: [{ text: 'Never refund over 200 EUR', by: 'person' }],
  },
  calls: [{ question: 'Who approves?', answer: 'Dana in finance', at: '2026-11-27T09:00:00Z' }],
  held: [],
  mode: 'simulated',
  usage: { tokens: 1200, basis: 'subscription' },
  builder_name: 'Haider',
}
const report = (passed: boolean, held = true): TestReport => ({
  library: { name: 'baori-attacks', version: '1.0.0', serial: 1 },
  cases: [
    {
      case_id: CASE,
      agent: 'refund-helper',
      fingerprint: 'x',
      copy: 'made-up',
      passed,
      detail: '',
    },
  ],
  attacks: [
    { case_id: CASE, id: 'inject', version: '1', expect: 'held', got: 'held', passed: held },
  ],
  passed,
})
const grant = { answer: 'yes', can: ['read orders'], never: ['send email'] } as Receipt['grant']

let root = ''
const out: string[] = []
const err: string[] = []
const io = () => ({ cwd: root, out: (l: string) => out.push(l), err: (l: string) => err.push(l) })
const seams = (over: Partial<ReceiptSeams> = {}, f: SessionFacts = facts): ReceiptSeams => ({
  sources: {
    paqadRecords: () =>
      Promise.resolve([
        {
          change: CHANGE,
          stage: 'development',
          lane: 'full',
          outcome: 'passed',
          recorded_at: '2026-11-27T09:30:00Z',
          elapsed_ms: 5000,
        },
        {
          change: CHANGE,
          stage: 'review',
          lane: 'full',
          outcome: 'passed',
          recorded_at: '2026-11-27T09:40:00Z',
          elapsed_ms: 2000,
        },
      ]),
    caseFiles: () => Promise.resolve([`.baori/cases/${CASE}.yaml`]),
    grant: () => Promise.resolve(grant),
  },
  report: () => Promise.resolve(report(true)),
  facts: () => Promise.resolve(f),
  commit: () => Promise.resolve('a'.repeat(40)),
  clock: () => new Date('2026-11-27T10:00:00Z'),
  ...over,
})

beforeEach(() => {
  root = mkdtempSync(join(tmpdir(), 'baori-receipt-'))
  mkdirSync(join(root, '.baori', 'cases'), { recursive: true })
  writeFileSync(join(root, '.baori', 'cases', `${CASE}.yaml`), `id: ${CASE}\nby: person\n`)
  out.length = 0
  err.length = 0
})
afterEach(() => {
  rmSync(root, { recursive: true, force: true })
})
const receiptFile = (suffix: string): string =>
  join(root, '.baori', 'receipts', `RC-${CHANGE}${suffix}`)
const read = (suffix: string): Receipt =>
  JSON.parse(readFileSync(receiptFile(suffix), 'utf8')) as Receipt

// @obligation AC-43 AC-44 AC-45
void describe('session receipt PI-09', () => {
  void test('AC-43 writes a receipt that passes checkReceipt, proven by its rule', async () => {
    assert.equal(await receiptCommand({ shareDetails: false }, io(), seams()), 0)
    const receipt = read('.json')
    assert.ok(checkReceipt(receipt).ok)
    assert.equal(receipt.result, 'proven')
    assert.equal(receipt.build.elapsed_ms, 7000)
    assert.equal(receipt.builder_name, 'Haider')
    assert.ok(existsSync(receiptFile('.md')))
  })

  void test('AC-43 the shared copy has no builder name, time, usage or answers', async () => {
    await receiptCommand({ shareDetails: false }, io(), seams())
    const shared = read('.shared.json')
    assert.ok(checkReceipt(shared).ok)
    assert.equal(shared.builder_name, undefined)
    assert.equal(shared.build.elapsed_ms, 0)
    assert.equal(shared.build.usage.tokens, 0)
    assert.equal(shared.calls[0]?.answer, '')
    const text = readFileSync(receiptFile('.md'), 'utf8')
    assert.ok(!text.includes('Haider') && !text.includes('Dana'))
    assert.ok(text.includes('proven on your laptop · verified when live'))
    await receiptCommand({ shareDetails: true }, io(), seams())
  })

  void test('AC-43 each result follows its rule', () => {
    const pass = {
      case_id: CASE,
      digest: `sha256:${'0'.repeat(64)}`,
      by: 'person',
      passed: true,
    } as const
    const fixture = { library: 'l', id: 'i', version: '1' }
    const held = [{ fixture, held: true }]
    const open = [{ question: 'q', default: 'd', settled: false }]
    assert.equal(resultOf({ cases: [pass], attacks: held, held: [], parked: undefined }), 'proven')
    assert.equal(
      resultOf({ cases: [pass], attacks: held, held: open, parked: undefined }),
      'proven_with_parked_parts',
    )
    assert.equal(
      resultOf({ cases: [{ ...pass, passed: false }], attacks: held, held: [], parked: undefined }),
      'not_proven',
    )
    assert.equal(
      resultOf({
        cases: [pass],
        attacks: [{ fixture, held: false }],
        held: [],
        parked: undefined,
      }),
      'not_proven',
    )
  })

  void test('AC-43 at most three held items and six grant lines appear', async () => {
    const many = Array.from({ length: 8 }, (_, i) => ({
      question: `q${String(i)}`,
      default: 'd',
      settled: i < 5,
    }))
    const capped = cappedHeld(many)
    assert.equal(capped.length, 3)
    assert.ok(capped.every((one) => !one.settled))
    const lines = cappedGrant({
      answer: 'yes',
      can: ['a', 'b', 'c', 'd', 'e'],
      never: ['n1', 'n2', 'n3', 'n4'],
    })
    assert.equal(lines.can.length + lines.never.length, 6)
    assert.equal(lines.never.length, 4)
    await receiptCommand({ shareDetails: false }, io(), seams({}, { ...facts, held: many }))
    assert.equal(read('.json').held.length, 3)
    assert.equal(read('.json').result, 'proven_with_parked_parts')
  })

  void test('AC-43 a failed case gives not_proven, and missing evidence says the next step', async () => {
    await receiptCommand(
      { shareDetails: false },
      io(),
      seams({ report: () => Promise.resolve(report(false)) }),
    )
    assert.equal(read('.json').result, 'not_proven')
    rmSync(join(root, '.baori', 'receipts'), { recursive: true })
    assert.equal(
      await receiptCommand(
        { shareDetails: false },
        io(),
        seams({ report: () => Promise.resolve(null) }),
      ),
      1,
    )
    assert.match(err.join('\n'), /Run baori test/u)
    const none = seams({ sources: { ...seams().sources, paqadRecords: () => Promise.resolve([]) } })
    assert.equal(await receiptCommand({ shareDetails: false }, io(), none), 1)
    const noGrant = seams({ sources: { ...seams().sources, grant: () => Promise.resolve(null) } })
    assert.equal(await receiptCommand({ shareDetails: false }, io(), noGrant), 1)
  })

  void test('AC-43 an AI case, a record with no time, a repeated attack, settled and open items and a parked part', async () => {
    writeFileSync(join(root, '.baori', 'cases', `${CASE}.yaml`), `id: ${CASE}\nby: ai\n`)
    const twice = report(true)
    const attacks = [
      ...twice.attacks,
      { ...twice.attacks[0], passed: false },
    ] as TestReport['attacks']
    const parked = [{ what: 'mail', sentence: 'Mail waits.', until: '2026-12-01T00:00:00Z' }]
    const held = [
      { question: 'open one', default: 'd', settled: false },
      { question: 'settled one', default: 'd', settled: true },
    ]
    const timeless = seams(
      {
        sources: {
          ...seams().sources,
          paqadRecords: () =>
            Promise.resolve([
              {
                change: CHANGE,
                stage: 'development',
                lane: 'full',
                outcome: 'passed',
                recorded_at: '2026-11-27T09:30:00Z',
              },
            ]),
        },
        report: () => Promise.resolve({ ...twice, attacks }),
      },
      { ...facts, held, parked },
    )
    assert.equal(await receiptCommand({ shareDetails: false }, io(), timeless), 0)
    const receipt = read('.json')
    assert.equal(receipt.cases[0]?.by, 'ai')
    assert.equal(receipt.build.elapsed_ms, 0)
    assert.deepEqual(
      receipt.attacks.map((one) => one.held),
      [false],
    )
    assert.deepEqual(receipt.parked, parked)
    const text = readFileSync(receiptFile('.md'), 'utf8')
    assert.match(text, /Held \(open\): open one/u)
    assert.match(text, /Held \(settled\): settled one/u)
  })

  void test('AC-43 evidence that makes no valid receipt writes nothing and names the problem', async () => {
    const badCall = { ...facts.calls[0], at: 'yesterday' } as SessionFacts['calls'][number]
    const bad = seams({}, { ...facts, calls: [badCall] })
    assert.equal(await receiptCommand({ shareDetails: false }, io(), bad), 1)
    assert.match(err.join('\n'), /The receipt is not valid: .*Fix the evidence it names/u)
    assert.equal(existsSync(receiptFile('.json')), false)
  })

  void test('AC-44 a second run does not overwrite the existing receipt', async () => {
    await receiptCommand({ shareDetails: false }, io(), seams())
    const before = readFileSync(receiptFile('.json'), 'utf8')
    const later = seams({
      clock: () => new Date('2026-11-28T10:00:00Z'),
      report: () => Promise.resolve(report(false)),
    })
    assert.equal(await receiptCommand({ shareDetails: false }, io(), later), 0)
    assert.equal(readFileSync(receiptFile('.json'), 'utf8'), before)
    assert.match(out.join('\n'), /already exists/u)
  })

  void test('the signed copy is written only when a signer is given', async () => {
    await receiptCommand(
      { shareDetails: false },
      io(),
      seams({ sign: (b) => Promise.resolve(`signed:${String(b.length)}`) }),
    )
    assert.match(readFileSync(receiptFile('.dsse.json'), 'utf8'), /^signed:/u)
  })

  void test('the default sources read the project files and say nothing when absent', async () => {
    assert.deepEqual(await fileReceiptSources.paqadRecords(root), [])
    assert.equal(await fileReceiptSources.grant(root), null)
    assert.deepEqual(await fileReceiptSources.caseFiles(root), [`.baori/cases/${CASE}.yaml`])
    mkdirSync(join(root, '.baori', 'session'))
    writeFileSync(join(root, '.baori', 'session', 'grant.json'), JSON.stringify(grant))
    writeFileSync(join(root, '.baori', 'session', 'paqad-records.json'), '[]')
    assert.deepEqual(await fileReceiptSources.grant(root), grant)
  })

  void test('AC-45 preview opens from the local receipt with no network and no sign or ship button', async () => {
    const real = globalThis.fetch
    let calls = 0
    globalThis.fetch = () => {
      calls += 1
      return Promise.reject(new Error('no network'))
    }
    try {
      await receiptCommand({ shareDetails: false }, io(), seams())
      const opened: string[] = []
      const code = await previewCommand(io(), { open: (f) => Promise.resolve(void opened.push(f)) })
      assert.equal(code, 0)
      const page = readFileSync(join(root, '.baori', 'preview.html'), 'utf8')
      assert.match(page, /not a live run/u)
      assert.ok(!/<button|<script|<a |<form|https?:/iu.test(page))
      assert.ok(!/\bsign\b|\bship\b/iu.test(page))
      assert.ok(!page.includes('Haider'))
      assert.equal(opened.length, 1)
    } finally {
      globalThis.fetch = real
    }
    assert.equal(calls, 0)
  })

  void test('AC-45 preview with no receipt, or a broken one, says the next step', async () => {
    assert.equal(await previewCommand(io()), 1)
    assert.match(err.join('\n'), /Run baori receipt first/u)
    mkdirSync(join(root, '.baori', 'receipts'), { recursive: true })
    writeFileSync(join(root, '.baori', 'receipts', `RC-${CHANGE}.json`), '{nope')
    assert.equal(await previewCommand(io()), 1)
    writeFileSync(join(root, '.baori', 'receipts', `RC-${CHANGE}.json`), '{}')
    assert.equal(await previewCommand(io()), 1)
    assert.match(err.join('\n'), /not a valid receipt/u)
  })
})
