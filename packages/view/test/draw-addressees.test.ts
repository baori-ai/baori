import assert from 'node:assert/strict'
import { test } from 'node:test'

import { ApprovalCard } from '../src/components/panel/card/ApprovalCard.js'
import { ReplayCard } from '../src/components/story/ReplayCard.js'
import type { Clock } from '../src/data/clock.js'
import { reduceAll } from '../src/state/reduce-run.js'
import { addresseeRows, otherShows } from '../src/state/answer.js'
import type { ApprovalState } from '../src/state/run-state.js'
import { render } from './draw-support.js'
import { approvalOf, refundEvents } from './events-support.js'

const noop = (): void => undefined
const clock: Clock = { now: () => 1000, every: () => noop, after: () => noop }

const rows = [
  { label: 'From', names: ['desk@example.com'], text: 'desk@example.com' },
  {
    label: 'To',
    names: ['ann@example.com', 'bo@example.com'],
    text: 'ann@example.com, bo@example.com',
  },
  { label: 'Cc', names: [], text: 'nobody named' },
  { label: 'Bcc', names: [], text: 'not known' },
  { label: 'Reply-To', names: ['ed@example.com'], text: 'ed@example.com' },
  { label: 'Invitees', names: ['fa@example.com'], text: 'fa@example.com' },
]

const addressed = (): ApprovalState => {
  const found = approvalOf(reduceAll(refundEvents().slice(0, 35)), 'largeRefund')
  assert.ok(found !== undefined)
  return { ...found, shows: { amount: 140, 'baori.addressees': rows } }
}

const drawn = (): string =>
  render(ApprovalCard, {
    approval: addressed(),
    answering: false,
    takeFocus: false,
    clock,
    onAnswer: noop,
    onFreshRead: noop,
  })

void test('AC-8: the console card shows From, To, Cc, Bcc, Reply-To and Invitees in order above the shows', () => {
  const markup = drawn()
  const at = rows.map(({ label }) => markup.indexOf(`data-addressee="${label}"`))
  assert.ok(
    at.every((place, index) => place > (at[index - 1] ?? -1)),
    markup,
  )
  assert.ok(markup.indexOf('data-addressee="Invitees"') < markup.indexOf('>amount<'), markup)
  assert.ok(!markup.includes('<details') && !markup.includes('baori.addressees'), markup)
})

void test('AC-6: an empty addressee reads nobody named and an unreadable one not known', () => {
  const markup = drawn()
  assert.ok(markup.includes('data-addressee="Cc">nobody named<'), markup)
  assert.ok(markup.includes('data-addressee="Bcc">not known<'), markup)
  assert.ok(markup.includes('ann@example.com, bo@example.com'), markup)
})

void test('AC-8: the rows read safely from any shown value and the replay card shows them too', () => {
  assert.deepEqual(addresseeRows({ 'baori.addressees': [null, { label: 'To', names: 'x' }] }), [
    { label: '', names: [], text: 'not known' },
    { label: 'To', names: [], text: 'not known' },
  ])
  assert.deepEqual(addresseeRows({}), [])
  assert.deepEqual(otherShows({ a: 1, 'baori.addressees': [] }), { a: 1 })
  const replay = render(ReplayCard, {
    approval: addressed(),
    step: undefined,
    reel: { beats: [] } as never,
    index: 0,
    deciding: false,
  })
  assert.ok(replay.indexOf('data-addressee="From"') < replay.indexOf('>amount<'), replay)
})
