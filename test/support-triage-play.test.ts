import assert from 'node:assert/strict'
import { after, before, test } from 'node:test'

import { reduceAll } from '../packages/view/src/state/reduce-run.js'
import type { Event } from '../packages/contract/src/index.js'
import { devHeaders, eventsUntil, stopLeftovers, triageCopy, type Dev } from './cli-harness.js'
import {
  customOf,
  endOf,
  playDesk,
  signedTicket,
  stepOf,
  type DeskTicket,
} from './connectors/support-triage.js'
import { finished, type StreamEvent } from './worker-harness.js'

let dev: Dev
let base = ''
const runs: Record<string, readonly StreamEvent[]> = {}
const answers: Record<string, { status: number; runId: string | undefined }> = {}

const sara: DeskTicket = {
  id: 'T-11',
  customerId: 'C-21',
  orderId: 'A-1002',
  body: 'My order has not arrived.',
}
const tickets: Record<string, DeskTicket> = {
  sara1: sara,
  sara2: { ...sara, id: 'T-12', body: 'Still nothing. My parcel has not arrived.' },
  worn: {
    id: 'T-14',
    customerId: 'C-9',
    orderId: 'A-1003',
    body: 'Can I return shoes I wore once?',
  },
  belgium: { id: 'T-15', customerId: 'C-8', orderId: 'A-1004', body: 'Do you deliver to Belgium?' },
}

async function deliver(name: string, ticket: DeskTicket): Promise<void> {
  const signed = signedTicket(base, ticket)
  const answered = await fetch(signed.url, signed.init)
  const { runId } = (await answered.json()) as { runId?: string }
  answers[name] = { status: answered.status, runId }
  runs[name] = await eventsUntil(`${base}/api/runs/${String(runId)}/events`, finished)
}

before(async () => {
  dev = await playDesk(triageCopy())
  base = dev.value(/Run API: (\S+)/u).replace(/\/api\/runs$/u, '')
  for (const [name, ticket] of Object.entries(tickets)) await deliver(name, ticket)
})

after(async () => {
  process.kill(-(dev.child.pid ?? 0), 'SIGINT')
  await dev.ended
  stopLeftovers()
})

const of = (name: string): readonly StreamEvent[] => runs[name] ?? []

void test('AC-55: step 1, a Zendesk ticket arrives: a signed delivery starts one run, a resent one starts none and a tampered or unsigned one is refused', async () => {
  for (const name of Object.keys(tickets)) assert.equal(answers[name]?.status, 202, name)
  const signed = signedTicket(base, sara)
  const again = (await (await fetch(signed.url, signed.init)).json()) as { runId?: string }
  assert.equal(again.runId, answers.sara1?.runId)
  const tampered = {
    ...signed.init,
    body: JSON.stringify({ ...sara, customerId: 'C-22', subject: 'Question' }),
  }
  assert.equal((await fetch(signed.url, tampered)).status, 401)
  const unsigned = { ...signed.init, headers: { 'content-type': 'application/json' } }
  assert.equal((await fetch(signed.url, unsigned)).status, 401)
  const wrong = signedTicket(base, sara, 'not-the-webhook-secret')
  assert.equal((await fetch(wrong.url, wrong.init)).status, 401)
})

void test('AC-55: step 2, the notebook is read: a first ticket from a customer gets the defaults', () => {
  assert.equal(customOf(of('sara1'), 'memory.recalled')?.defaults, true)
  assert.deepEqual(stepOf(of('sara1'), 'customerNotes')?.output, { contacts: 0 })
})

void test('AC-55: step 3, the bookshelf is searched by words, with no key and no cost', () => {
  for (const name of Object.keys(tickets)) {
    const searched = customOf(of(name), 'knowledge.searched') ?? {}
    assert.equal(searched.search, 'words', name)
    assert.equal(searched.cost, undefined, name)
  }
})

void test('AC-55: step 4, the order the ticket names is looked up in the order book', () => {
  assert.deepEqual(stepOf(of('sara1'), 'order')?.output, {
    id: 'A-1002',
    total: 40,
    currency: 'EUR',
    status: 'shipped',
  })
})

void test('AC-55: step 5, a customer writing again about the same order is put first', () => {
  assert.equal(stepOf(of('sara1'), 'secondContact')?.status, 'skipped')
  const sent = customOf(of('sara2'), 'notify.sent')
  assert.equal(sent?.preview, 'Second time about the same order (A-1002)')
  assert.match(String(stepOf(of('sara2'), 'reply')?.output), /^Sorry you had to write again/u)
})

void test('AC-55: step 6, a question the bookshelf cannot answer goes to a person with no invented answer', () => {
  const belgium = of('belgium')
  assert.deepEqual(stepOf(belgium, 'policies')?.output, [])
  assert.deepEqual(customOf(belgium, 'gate.stopped')?.action, { action: 'handover', to: 'support' })
  assert.equal(stepOf(belgium, 'reply'), undefined)
  assert.equal(endOf(belgium).outcome, 'stopped')
})

void test('AC-55: step 7, the reply is drafted from the passages and cites the one it rests on', () => {
  const passages = stepOf(of('worn'), 'policies')?.output as { address: string }[]
  assert.equal(passages.at(0)?.address, 'Returns > Worn shoes')
  assert.match(
    String(stepOf(of('worn'), 'reply')?.output),
    /See Returns > Worn shoes \(knowledge\/policies\)/u,
  )
})

void test('AC-55: step 8, the notebook is written with the topic and one more contact', () => {
  for (const name of ['sara1', 'sara2', 'worn']) {
    const remembered = customOf(of(name), 'memory.remembered') ?? {}
    assert.equal(remembered.wouldRemember, true, name)
    assert.equal(remembered.store, 'fake', name)
  }
  assert.deepEqual(stepOf(of('sara2'), 'customerNotes')?.output, {
    contacts: 1,
    lastTopic: 'knowledge/policies/delivery.md',
  })
})

void test('AC-55: step 9, the ticket is triaged: the run ends with the reply and whether the owner looks first', () => {
  const first = endOf(of('sara1'))
  const second = endOf(of('sara2'))
  assert.deepEqual(
    [first.outcome, (first.result as { secondContact?: boolean }).secondContact],
    ['completed', false],
  )
  assert.deepEqual(
    [second.outcome, (second.result as { secondContact?: boolean }).secondContact],
    ['completed', true],
  )
  assert.match(String((second.result as { reply?: string }).reply), /Order A-1002 is shipped/u)
})

void test('AC-55: the notebook and bookshelf step: the living view shows both, with no id or ticket text', () => {
  const returning = reduceAll(of('sara2') as unknown as Event[])
  const worn = reduceAll(of('worn') as unknown as Event[])
  assert.deepEqual(
    (returning.notebook ?? []).map((line) => line.verb),
    ['recall', 'remember'],
  )
  const shelf = [...(returning.bookshelf ?? []), ...(worn.bookshelf ?? [])]
  assert.equal(shelf.length, 2)
  assert.ok(shelf.at(1)?.passages.some((passage) => passage.id === 'Returns > Worn shoes') === true)
  const drawn = JSON.stringify([returning.notebook, shelf])
  for (const hidden of ['C-21', 'C-9', 'Can I return shoes', 'Still nothing'])
    assert.ok(!drawn.includes(hidden), hidden)
})

void test('AC-55: the play needs no key: no model or Zendesk key is set and the dev key is the only one used', () => {
  assert.deepEqual(Object.keys(devHeaders), ['authorization'])
  assert.ok(
    dev.lines().some((line) => line.includes('Dev key: DEV_KEY is in use')),
    dev.lines().join('\n'),
  )
})
