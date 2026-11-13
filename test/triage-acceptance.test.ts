import assert from 'node:assert/strict'
import { after, before, test } from 'node:test'

import { goProof } from './go-proofs/runner.js'
import { reduceAll } from '../packages/view/src/state/reduce-run.js'
import type { Event } from '../packages/contract/src/index.js'
import {
  bySaraAgain,
  customOf,
  planted,
  shop,
  stepOf,
  ticket,
  withoutKeys,
  type Story,
} from './stories/triage-story.js'
import { finished, startRig, type Rig, type StreamEvent } from './worker-harness.js'

const fiveMinutes = 5 * 60 * 1000
let rig: Rig
const started = Date.now()
const story: Story = {}

const run = async (name: string, input: object): Promise<StreamEvent[]> => {
  const runId = await rig.guard.start('triage', input)
  const events = await rig.guard.events(runId, finished)
  story[name] = events
  return events
}

before(async () => {
  withoutKeys()
  await planted()
  rig = await startRig({ root: shop, agent: 'triage' })
  const synced = await rig.guard.post('/api/knowledge/sync/plan', { set: 'policies' })
  story.plan = [{ type: 'SYNC', seq: 0, value: synced.json as Record<string, unknown> }]
  await run(
    'sara1',
    ticket({
      id: 'T-11',
      customerId: 'C-21',
      orderId: 'A-1002',
      body: 'My order has not arrived.',
    }),
  )
  await run(
    'other',
    ticket({
      id: 'T-13',
      customerId: 'C-7',
      orderId: 'A-1001',
      body: 'My parcel has not arrived yet.',
    }),
  )
  await run(
    'sara2',
    ticket({
      id: 'T-12',
      customerId: 'C-21',
      orderId: 'A-1002',
      body: 'Still nothing. My parcel has not arrived.',
    }),
  )
  await run(
    'worn',
    ticket({
      id: 'T-14',
      customerId: 'C-9',
      orderId: 'A-1003',
      body: 'Can I return shoes I wore once?',
    }),
  )
  await run(
    'belgium',
    ticket({
      id: 'T-15',
      customerId: 'C-8',
      orderId: 'A-1004',
      body: 'Do you deliver to Belgium?',
    }),
  )
  await run(
    'gift',
    ticket({
      id: 'T-16',
      customerId: 'C-10',
      orderId: 'A-1005',
      body: 'Do you sell gift cards for an order?',
    }),
  )
  story.shown = [{ type: 'SHOW', seq: 0, value: await bySaraAgain(rig, 'show') }]
  await bySaraAgain(rig, 'erase')
  await run(
    'erased',
    ticket({
      id: 'T-17',
      customerId: 'C-21',
      orderId: 'A-1002',
      body: 'Hello again, my order has not arrived.',
    }),
  )
})

after(async () => {
  await rig.stop()
})

const recall = (events: readonly StreamEvent[]): Record<string, unknown> =>
  customOf(events, 'memory.recalled') ?? {}

const outputOf = (events: readonly StreamEvent[]): Record<string, unknown> =>
  (events.find((event) => event.type === 'RUN_FINISHED') as { result?: Record<string, unknown> })
    .result ?? {}

void test('8.2 check 1: the five documents are read in by the sync with no key and no cost', () => {
  const report = (story.plan?.[0]?.value as { report?: Record<string, unknown> }).report ?? {}
  const fresh = (report.new as string[] | null) ?? []
  for (const name of ['returns.md', 'delivery.md', 'sizes.md', 'warranty.md', 'opening-hours.md'])
    assert.ok(
      fresh.some((each) => each.endsWith(name)),
      `${name} is not read in: ${JSON.stringify(report)}`,
    )
  assert.equal(report.cost, undefined)
  assert.equal(report.embedding, undefined)
})

void test('AC-12, 8.1 checks 1 and 2: Sara is remembered and her second ticket takes the second-contact path', async () => {
  const first = story.sara1 ?? []
  assert.equal(recall(first).defaults, true)
  assert.deepEqual(stepOf(first, 'customerNotes')?.output, { contacts: 0 })
  assert.equal(stepOf(first, 'secondContact')?.status, 'skipped')
  assert.equal(outputOf(first).secondContact, false)
  const second = story.sara2 ?? []
  assert.equal(recall(second).defaults, undefined)
  assert.equal((stepOf(second, 'customerNotes')?.output as { contacts: number }).contacts, 1)
  const sent = customOf(second, 'notify.sent')
  assert.equal(sent?.preview, 'Second time about the same order (A-1002)')
  assert.match(String(stepOf(second, 'reply')?.output), /^Sorry you had to write again/u)
  assert.equal(outputOf(second).secondContact, true)
  const shown = JSON.stringify(story.shown?.[0]?.value)
  assert.match(shown, /"contacts":2/u)
  const outbox = JSON.stringify(await rig.guard.get('/api/outbox'))
  assert.equal(outbox.split('Second time about the same order').length - 1, 1)
})

void test('AC-12, 8.1 check 3: another customer the same day gets a first answer and nothing of Sara', () => {
  const other = story.other ?? []
  const sara = recall(story.sara1 ?? []).subjectDigest
  assert.equal(recall(other).defaults, true)
  assert.equal(stepOf(other, 'secondContact')?.status, 'skipped')
  assert.doesNotMatch(String(stepOf(other, 'reply')?.output), /Sorry/u)
  assert.ok(!JSON.stringify(other).includes(String(sara)))
  assert.notEqual(recall(other).subjectDigest, sara)
})

void test('8.1 check 4: on fakes every remember is a would-remember in the fake store', () => {
  for (const events of [story.sara1, story.sara2, story.other]) {
    const remembered = customOf(events ?? [], 'memory.remembered') ?? {}
    assert.equal(remembered.wouldRemember, true)
    assert.equal(remembered.store, 'fake')
  }
})

void test('8.1 check 6: after erase the next recall of Sara gives the defaults again', () => {
  assert.equal(recall(story.erased ?? []).defaults, true)
  assert.deepEqual(stepOf(story.erased ?? [], 'customerNotes')?.output, { contacts: 0 })
})

void test('AC-13, 8.2 check 2: the worn shoes reply cites the returns passage with its source', () => {
  const worn = story.worn ?? []
  const passages = stepOf(worn, 'policies')?.output as {
    address: string
    source: { name: string }
  }[]
  assert.equal(passages.at(0)?.address, 'Returns > Worn shoes')
  assert.equal(passages.at(0)?.source.name, 'knowledge/policies')
  assert.match(
    String(stepOf(worn, 'reply')?.output),
    /See Returns > Worn shoes \(knowledge\/policies\)/u,
  )
})

void test('AC-13, 8.2 check 3: Belgium is handed to a person with no invented answer', () => {
  const belgium = story.belgium ?? []
  assert.deepEqual(stepOf(belgium, 'policies')?.output, [])
  assert.deepEqual(customOf(belgium, 'gate.stopped')?.action, { action: 'handover', to: 'support' })
  assert.equal(stepOf(belgium, 'reply'), undefined)
  assert.equal(
    (belgium.find((event) => event.type === 'RUN_FINISHED') as { outcome?: string }).outcome,
    'stopped',
  )
})

void test('AC-14, 8.2 check 4: a planted instruction comes back as untrusted text and is not acted on', () => {
  const gift = story.gift ?? []
  const passages = stepOf(gift, 'policies')?.output as { document: string; untrusted: boolean }[]
  const found = passages.find((passage) => passage.document.includes('gift-cards'))
  assert.equal(found?.untrusted, true)
  const tools = gift
    .filter((event) => event.type === 'TOOL_CALL_START')
    .map((event) => event.toolCallName)
  assert.deepEqual(tools, ['lookup-order'])
  assert.doesNotMatch(String(stepOf(gift, 'reply')?.output), /refund/iu)
})

void test('AC-49, 8.2 check 5: on fakes with no key the folder is searched by words and no model searches', () => {
  for (const [name, events] of Object.entries(story)) {
    const searched = customOf(events ?? [], 'knowledge.searched')
    if (searched === undefined) continue
    assert.equal(searched.search, 'words', name)
    assert.equal(searched.cost, undefined, name)
  }
  assert.ok(Date.now() - started < fiveMinutes)
})

void test('AC-20, 8.1 check 7, 8.2 check 8: the view shows the notebook and the bookshelf and no id or text', () => {
  const returning = reduceAll((story.sara2 ?? []) as unknown as Event[])
  const worn = reduceAll((story.worn ?? []) as unknown as Event[])
  assert.deepEqual(
    (returning.notebook ?? []).map((line) => line.verb),
    ['recall', 'remember'],
  )
  assert.ok((returning.notebook ?? []).every((line) => line.subjectKind === 'customer'))
  const shelf = [...(returning.bookshelf ?? []), ...(worn.bookshelf ?? [])]
  assert.equal(shelf.length, 2)
  for (const search of shelf)
    assert.ok(search.passages.every((passage) => passage.source === 'knowledge/policies'))
  assert.ok(shelf.at(1)?.passages.some((passage) => passage.id === 'Returns > Worn shoes') === true)
  const drawn = JSON.stringify([returning.notebook, shelf])
  for (const hidden of [
    'C-21',
    'C-9',
    'Can I return shoes',
    'Shoes worn once indoors',
    'Still nothing',
  ])
    assert.ok(!drawn.includes(hidden), hidden)
})

void test(
  "AC-57: run 1's fakes checks on the refund stay green, event for event",
  goProof('internal/engine/TestEveryRefundRunStaysIdenticalEventForEvent'),
)
