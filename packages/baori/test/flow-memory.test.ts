import assert from 'node:assert/strict'
import { test } from 'node:test'

import { z } from 'zod'

import type { Passage } from '@baori/contract'

import { Agent, BuildError, Knowledge, Memory } from '../src/index.js'
import { FindOrder } from './__fixtures__/shop/app/tools/FindOrder.js'

class CustomerNotes extends Memory {
  override readonly key = 'notes'
  override readonly subject = 'customer'
  override readonly shape = z.object({
    contacts: z.number().default(0),
    topics: z.array(z.string()),
  })
}

class Policies extends Knowledge {
  override readonly key = 'policies'
}

class Desk extends Agent {
  override readonly input = z.strictObject({ customerId: z.string(), question: z.string() })
}

const desk = new Desk()

void test('FR-14: recall, remember, forget and search record memory and knowledge lines with their verb', () => {
  const nodes = desk
    .recall(CustomerNotes)
    .about((c) => c.input.customerId)
    .search(Policies)
    .for((c) => c.input.question)
    .remember(CustomerNotes)
    .with(() => ({ topics: 'refund' }))
    .increment('contacts')
    .append('topics')
    .orContinue()
    .forget(CustomerNotes)
    .record().nodes
  assert.deepEqual(
    nodes.map((node) => [node.kind, node.verb, node.line]),
    [
      ['memory', 'recall', 1],
      ['knowledge', 'search', 2],
      ['memory', 'remember', 3],
      ['memory', 'forget', 4],
    ],
  )
  assert.equal(typeof nodes[0]?.about, 'function')
  assert.equal(typeof nodes[1]?.question, 'function')
  const remember = nodes[2]
  assert.ok(remember !== undefined)
  assert.deepEqual(remember.increment, ['contacts'])
  assert.deepEqual(remember.appendTo, ['topics'])
  assert.equal(remember.optional, true)
})

void test('FR-14: increment and append called twice keep every field named', () => {
  const node = desk
    .search(Policies)
    .remember(CustomerNotes)
    .increment('a')
    .increment('b')
    .append('x')
    .append('y')
    .record().nodes[1]
  assert.ok(node !== undefined)
  assert.deepEqual(node.increment, ['a', 'b'])
  assert.deepEqual(node.appendTo, ['x', 'y'])
})

void test('FR-14: recall grows the context by the memory key and search by the set key', () => {
  desk
    .recall(CustomerNotes)
    .search(Policies)
    .step(FindOrder)
    .with((c) => {
      const contacts: number = c.notes.contacts
      const found: readonly Passage[] = c.policies
      return { orderId: `${String(contacts)}${String(found.length)}` }
    })
  assert.ok(true)
})

const refusals: readonly (readonly [string, () => unknown, RegExp])[] = [
  [
    'about on a step',
    () => desk.step(FindOrder).about(() => 1),
    /^\.about\(\) on line 1 applies to memory or knowledge lines/,
  ],
  [
    'for on a memory line',
    () => desk.recall(CustomerNotes).for(() => 1),
    /^\.for\(\) on line 1 applies to knowledge lines/,
  ],
  [
    'increment on a search',
    () => desk.search(Policies).increment('a'),
    /^\.increment\(\) on line 1 applies to memory lines/,
  ],
  [
    'append on a step',
    () => desk.step(FindOrder).append('a'),
    /^\.append\(\) on line 1 applies to memory lines/,
  ],
  [
    'with on a search',
    () => desk.search(Policies).with(() => ({})),
    /^\.with\(\) on line 1 applies to step or memory lines/,
  ],
]

for (const [name, build, sentence] of refusals) {
  void test(`FR-14: ${name} is refused with the misplaced modifier sentence`, () => {
    assert.throws(
      build,
      (error: unknown) => error instanceof BuildError && sentence.test(error.message),
    )
  })
}

void test('FR-14: when, optional, orContinue and title apply to memory and knowledge lines', () => {
  const nodes = desk
    .recall(CustomerNotes)
    .when((c) => c.input.customerId)
    .optional()
    .title('Recall the notes')
    .search(Policies)
    .orContinue()
    .when('there is a question', (c) => c.input.question)
    .record().nodes
  const recall = nodes[0]
  assert.ok(recall !== undefined)
  assert.equal(recall.title, 'Recall the notes')
  assert.equal(recall.optional, true)
  assert.equal(nodes[1]?.condition?.label, 'there is a question')
})
