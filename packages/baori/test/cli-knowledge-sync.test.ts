import { createServer, type IncomingMessage, type Server } from 'node:http'
import type { AddressInfo } from 'node:net'

import assert from 'node:assert/strict'
import { afterEach, test } from 'node:test'

import { devKey } from '@baori/contract'

import { reportLines, type SyncReport } from '../src/cli/knowledge/sync-report.js'
import { main } from '../src/cli/main.js'
import { keep } from './cli-support.js'

interface Heard {
  readonly path: string | undefined
  readonly authorization: string | undefined
  readonly body: Record<string, unknown>
}

let open: Server | undefined

afterEach(() => {
  open?.close()
  open = undefined
})

const report: SyncReport = {
  set: 'policies',
  new: ['returns.md', 'notes.txt'],
  changed: ['delivery.md'],
  deleted: ['old.md'],
  waiting: null,
  unchanged: 2,
  unstructured: ['notes.txt'],
  personal: [{ document: 'notes.txt', kinds: ['email address'] }],
  notRead: [{ name: 'scan.pdf', reason: 'PDF is not read at launch' }],
  refused: null,
  failed: null,
  embedding: 'small',
  toEmbed: 7,
  cost: { tokensIn: 420, money: { amount: 0.0000084, currency: 'USD' } },
}

const applied = {
  report,
  run: 'run_sync1',
  applied: { Documents: 3, Embedded: 0, Waiting: 7, Removed: 1, Outcome: 'declined' },
}

/** What the recording guard answers an apply with; a test may take the run id away. */
let appliedNow: object = applied

async function bodyOf(request: IncomingMessage): Promise<string> {
  let text = ''
  for await (const chunk of request) text += String(chunk)
  return text
}

async function recordingGuard(
  heard: Heard[],
  plan: object = { report, token: 'sync_1' },
  status = 200,
): Promise<string> {
  open = createServer((request, response) => {
    void bodyOf(request).then((body) => {
      heard.push({
        path: request.url,
        authorization: request.headers.authorization,
        body: JSON.parse(body) as Record<string, unknown>,
      })
      response.writeHead(status, { 'content-type': 'application/json' })
      const answer =
        status !== 200
          ? { error: 'no loaded agent searches this knowledge set' }
          : request.url?.endsWith('/plan') === true
            ? plan
            : appliedNow
      response.end(JSON.stringify(answer))
    })
  })
  await new Promise<void>((done) => open?.listen(0, '127.0.0.1', done))
  return `http://127.0.0.1:${String((open.address() as AddressInfo).port)}`
}

const noTerminal = { buildGuard: () => Promise.resolve(''), terminal: () => undefined }

void test('AC-26: with no terminal and no --yes, knowledge:sync prints the report, embeds nothing and ends declined naming --yes', async () => {
  const heard: Heard[] = []
  const url = await recordingGuard(heard)
  const io = keep(process.cwd())
  assert.equal(await main(['knowledge:sync', 'policies', '--url', url], io, noTerminal), 0)
  assert.deepEqual(
    heard.map((one) => one.path),
    ['/api/knowledge/sync/plan', '/api/knowledge/sync/apply'],
  )
  assert.equal(heard[0]?.authorization, `Bearer ${devKey}`)
  assert.deepEqual(heard[1]?.body, { set: 'policies', token: 'sync_1', goAhead: false })
  const printed = io.lines.join('\n')
  assert.match(printed, /Documents without structure: notes\.txt/u)
  assert.match(printed, /Possible personal data in notes\.txt: email address/u)
  assert.match(printed, /Embeddings: 7 passages with small, about 420 tokens, 0\.000008 USD/u)
  assert.match(printed, /--yes/u)
  assert.match(printed, /\(declined\)/u)
  assert.match(
    printed,
    /waiting\. Run run_sync1\.$/mu,
    'AC-24: the run id prints beside the report',
  )
  const costAt = io.lines.findIndex((line) => line.startsWith('Embeddings:'))
  const doneAt = io.lines.findIndex((line) => line.startsWith('Synced'))
  assert.ok(costAt >= 0 && costAt < doneAt, 'the cost prints before the sync is applied')
})

void test('AC-26: --yes gives the go-ahead with an operator key, and a person at the terminal is asked before any spend', async () => {
  const heard: Heard[] = []
  const url = await recordingGuard(heard)
  const io = keep(process.cwd())
  assert.equal(
    await main(
      ['knowledge:sync', 'policies', '--url', url, '--key', 'op', '--yes'],
      io,
      noTerminal,
    ),
    0,
  )
  assert.equal(heard[1]?.body.goAhead, true)
  assert.equal(heard[0]?.authorization, 'Bearer op')
  const asked: string[] = []
  const atTerminal = {
    buildGuard: () => Promise.resolve(''),
    terminal: () => (question: string) => {
      asked.push(question)
      return Promise.resolve(false)
    },
  }
  assert.equal(
    await main(['knowledge:sync', 'policies', '--url', url], keep(process.cwd()), atTerminal),
    0,
  )
  assert.match(asked[0] ?? '', /7 embeddings/u)
  assert.equal(heard[3]?.body.goAhead, false)
})

void test('knowledge:sync applies at once when nothing is embedded, and says a refusal of the guard', async () => {
  const heard: Heard[] = []
  const words = {
    ...report,
    embedding: undefined,
    toEmbed: 0,
    cost: undefined,
    new: null,
    changed: null,
    deleted: null,
    unstructured: null,
    personal: null,
    notRead: null,
    personalOverride: true,
  }
  const url = await recordingGuard(heard, { report: words, token: 'sync_2' })
  const io = keep(process.cwd())
  assert.equal(await main(['knowledge:sync', 'policies', '--url', url], io, noTerminal), 0)
  assert.equal(heard[1]?.body.goAhead, true)
  assert.match(io.lines.join('\n'), /spends nothing/u)
  open?.close()
  const refusing = await recordingGuard([], {}, 404)
  const refused = keep(process.cwd())
  assert.equal(await main(['knowledge:sync', 'nope', '--url', refusing], refused, noTerminal), 1)
  assert.match(refused.errors.join('\n'), /no loaded agent searches/u)
})

void test('knowledge:sync names its usage for a missing set, a missing --url, two sets or an unknown flag', async () => {
  for (const args of [[], ['policies'], ['a', 'b', '--url', 'x'], ['a', '--url', 'x', '--all']]) {
    const io = keep(process.cwd())
    assert.equal(await main(['knowledge:sync', ...args], io, noTerminal), 1)
    assert.match(io.errors.join('\n'), /baori knowledge:sync <set>/u)
  }
})

void test('the report says a personal set embeds through its audited override and a cost with no price', () => {
  const lines = reportLines({ ...report, personalOverride: true, cost: { tokensIn: 10 } })
  assert.ok(lines.some((line) => line.includes('audited override')))
  assert.ok(lines.some((line) => line.includes('at no stated price')))
  const free: SyncReport = { ...report, cost: {} }
  assert.ok(reportLines(free).some((line) => line.includes('about 0 tokens')))
})

void test('AC-24: a guard that keeps no runs gives no run id, and the report line ends at the counts', async () => {
  const heard: Heard[] = []
  appliedNow = { report, applied: applied.applied }
  const url = await recordingGuard(heard)
  const io = keep(process.cwd())
  try {
    assert.equal(await main(['knowledge:sync', 'policies', '--url', url], io, noTerminal), 0)
  } finally {
    appliedNow = applied
  }
  const synced = io.lines.find((line) => line.startsWith('Synced'))
  assert.match(synced ?? '', /7 waiting\.$/u)
  assert.doesNotMatch(synced ?? '', /Run /u)
})

void test('AC-10: the report line and the Synced line give the same number of deleted pages, and none the next time', async () => {
  for (const pages of [1, 0]) {
    const deleted = ['old.md'].slice(0, pages)
    appliedNow = { ...applied, applied: { ...applied.applied, Passages: 9, Removed: pages } }
    const url = await recordingGuard([], { report: { ...report, deleted }, token: 'sync_1' })
    const io = keep(process.cwd())
    try {
      assert.equal(await main(['knowledge:sync', 'policies', '--url', url], io, noTerminal), 0)
    } finally {
      appliedNow = applied
      open?.close()
    }
    const printed = io.lines.join('\n')
    assert.match(
      printed,
      new RegExp(`^Knowledge set policies: .*, ${String(pages)} deleted, `, 'mu'),
    )
    assert.match(printed, new RegExp(`^Synced policies .*, ${String(pages)} removed, `, 'mu'))
  }
})
