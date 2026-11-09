import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

import type { Event, Plan } from '@baori/contract'

import { buildStory, type Story } from '../src/state/story/story.js'
import { PACES } from '../src/state/story/timing.js'
import { packageRoot } from './bundle-support.js'
import { custom, made, stepRef } from './events-support.js'
import { begin, end, finished } from './story-support.js'

const invoicePlan = (): Plan =>
  JSON.parse(readFileSync(join(packageRoot, 'test/recordings/invoice-plan.json'), 'utf8')) as Plan

const REFUND_WORDS = /refund|ticket|order|money/i

const start = made(1, {
  type: 'RUN_STARTED',
  agent: 'invoice-review',
  version: '1',
  mode: 'fakes',
  threadId: 'inv-7',
  input: { id: 'INV-7', subject: 'March invoice', body: 'Please find the March invoice attached.' },
})

const lookups: readonly Event[] = [
  begin(2, 'kind', 'ai'),
  end(3, 'kind', { output: 'complete', untrusted: true }),
  begin(4, 'invoice'),
  end(5, 'invoice', { output: { id: 'INV-7', total: 900, currency: 'EUR', status: 'received' } }),
  begin(6, 'supplier'),
  end(7, 'supplier', { output: { id: 's1', name: 'Nordwind', since: '2019-02-01' } }),
  begin(8, 'earlier'),
  end(9, 'earlier', { output: { count: 4 } }),
  begin(10, 'largeInvoice', 'approval'),
  custom(11, 'approval.requested', {
    approvalId: 'apr_1',
    step: stepRef('largeInvoice', 'approval'),
    approvers: ['finance-lead'],
    count: 1,
  }),
]

const stoppedAt = (seq: number): Event =>
  finished(seq, {
    threadId: 'inv-7',
    outcome: 'stopped',
    stoppedBy: stepRef('largeInvoice', 'approval'),
  })

const declined: readonly Event[] = [
  start,
  ...lookups,
  custom(12, 'approval.answered', {
    approvalId: 'apr_1',
    decision: 'declined',
    by: 'lena@northwind.example',
    comment: 'The VAT line is missing.',
  }),
  stoppedAt(13),
]

const expired: readonly Event[] = [
  start,
  ...lookups,
  custom(12, 'approval.expired', {
    approvalId: 'apr_1',
    step: stepRef('largeInvoice', 'approval'),
  }),
  stoppedAt(13),
]

const storyOf = (plan: Plan, events: readonly Event[]): Story =>
  buildStory(plan, events, { pace: PACES.normal, reduced: false })

const toldWords = (story: Story): string =>
  [
    story.ticket,
    story.receipt.headline,
    ...story.receipt.rows.map(({ text }) => text),
    ...story.beats.flatMap(({ caption, stamps }) => [caption, ...stamps.map(({ text }) => text)]),
  ].join('\n')

void test('AC-2: a declined invoice review tells its story with no refund word', () => {
  const told = toldWords(storyOf(invoicePlan(), declined))
  assert.doesNotMatch(told, REFUND_WORDS)
})

void test('AC-2: an expired invoice review tells its story with no refund word', () => {
  const told = toldWords(storyOf(invoicePlan(), expired))
  assert.doesNotMatch(told, REFUND_WORDS)
  assert.match(told, /so the run stops safely\. Nothing was changed\./)
})

void test('AC-4: the invoice story takes its words from its own plan', () => {
  const story = storyOf(invoicePlan(), declined)
  const told = toldWords(story)
  assert.match(
    told,
    /An invoice arrives: “March invoice”\. It says: “Please find the March invoice attached\.”/,
  )
  assert.match(told, /The invoice’s own words are marked untrusted from here on\./)
  assert.match(told, /invoice INV-7, 900 EUR, received/)
  assert.match(told, /Nordwind, supplier since 2019/)
  assert.match(told, /4 earlier invoices/)
  assert.match(told, /The invoice total is 900, over 500/)
  assert.match(told, /Lena declined\. “The VAT line is missing\.” The invoice review stops here\./)
  assert.equal(story.ticket, 'Invoice INV-7 · March invoice')
})

void test('AC-3: a plan with no promise and no title tells neutral words', () => {
  const bare = Object.fromEntries(
    Object.entries(invoicePlan()).filter(([key]) => key !== 'manifest' && key !== 'title'),
  ) as unknown as Plan
  const told = toldWords(storyOf(bare, declined))
  assert.match(told, /A request arrives: “March invoice”\./)
  assert.match(told, /The run stops here\./)
  assert.match(toldWords(storyOf(bare, expired)), /Nothing was changed\./)
  assert.equal(storyOf(bare, declined).ticket, 'Request INV-7 · March invoice')
})
