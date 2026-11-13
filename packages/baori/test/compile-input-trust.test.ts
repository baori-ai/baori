import assert from 'node:assert/strict'
import { test } from 'node:test'

import { readsUntrusted } from '../src/compile/memory/about-trust.js'
import { stampInputTrust } from '../src/compile/memory/input-trust.js'
import { propertiesOf } from '../src/compile/scope.js'
import { allGrants, compileMemoryDesk, refusal } from './cases/memory-support.js'

const recall = '.recall(CustomerNotes).about((c) => c.input.customerId)'

const field = (
  input: Readonly<Record<string, unknown>> | undefined,
  name: string,
): Record<string, unknown> => propertiesOf(input)[name] ?? {}

void test('AC-68: free-text input fields are stamped untrusted and a field marked trusted is not', async () => {
  const input =
    'z.object({ customerId: z.string().meta({ trusted: true }), question: z.string().max(500), ' +
    "count: z.number(), mood: z.enum(['calm', 'cross']), ref: z.string().regex(/^r-[0-9]+$/), " +
    'oid: z.uuid(), gid: z.guid(), nid: z.nanoid(), lid: z.ulid(), cid: z.cuid() })'
  const { plan } = await compileMemoryDesk({ flow: recall, ...allGrants, input })
  assert.equal(field(plan.input, 'question').untrusted, true)
  for (const name of ['customerId', 'count', 'mood', 'ref', 'oid', 'gid', 'nid', 'lid', 'cid']) {
    assert.equal(field(plan.input, name).untrusted, undefined, name)
  }
  assert.equal(JSON.stringify(plan.input).includes('"trusted"'), false)
})

void test('AC-68: a list or map of text, a nullable text, text inside an object and a field of no kind are untrusted', () => {
  const stamped = stampInputTrust({
    type: 'object',
    properties: {
      tags: { type: 'array', items: { type: 'string' } },
      note: { anyOf: [{ type: 'string' }, { type: 'null' }] },
      order: {
        type: 'object',
        properties: { id: { type: 'string', format: 'uuid' }, text: { type: 'string' } },
      },
      shared: { type: 'object', trusted: true, properties: { name: { type: 'string' } } },
      anything: {},
      notes: { type: 'object', additionalProperties: { type: 'string' } },
      scores: { type: 'object', additionalProperties: { type: 'number' } },
      flag: { type: ['boolean', 'null'] },
      code: { type: ['string', 'null'], pattern: '^[A-Z]+$' },
    },
    $defs: { line: { type: 'string' } },
  })
  assert.equal(field(stamped, 'tags').untrusted, true)
  assert.equal(field(stamped, 'note').untrusted, true)
  const order = field(stamped, 'order')
  assert.equal(order.untrusted, undefined)
  assert.equal(field(order, 'text').untrusted, true)
  assert.equal(field(order, 'id').untrusted, undefined)
  assert.equal(field(field(stamped, 'shared'), 'name').untrusted, undefined)
  assert.equal(field(stamped, 'anything').untrusted, true)
  assert.equal(field(stamped, 'notes').untrusted, true)
  for (const name of ['scores', 'flag', 'code']) {
    assert.equal(field(stamped, name).untrusted, undefined, name)
  }
  assert.deepEqual(stamped.$defs, { line: { type: 'string', untrusted: true } })
})

void test('AC-62: an .about() that reads a free-text input field fails the build with the ruling B sentence', async () => {
  const flow = '.recall(CustomerNotes).about((c) => c.input.question)'
  const message = await refusal(compileMemoryDesk({ flow, ...allGrants }), 'memory-about-untrusted')
  assert.match(message, /reads input\.question, which is untrusted/)
  assert.match(message, /only a trusted value may name the subject \(ruling B\)/)
})

void test('AC-62: a search .about() that reads the whole input with free text in it fails the build', async () => {
  const flow = '.search(Policies).for((c) => c.input.question).about((c) => c.input)'
  const message = await refusal(compileMemoryDesk({ flow, ...allGrants }), 'memory-about-untrusted')
  assert.match(message, /reads input, which is untrusted/)
})

void test('AC-62: an id with no trusted mark is free text and is refused as a subject', async () => {
  const input = 'z.object({ customerId: z.string(), question: z.string() })'
  await refusal(compileMemoryDesk({ flow: recall, ...allGrants, input }), 'memory-about-untrusted')
})

void test('AC-62: a fixed choice may name the subject', async () => {
  const input = "z.object({ customerId: z.enum(['c-1', 'c-2']), question: z.string() })"
  const { plan } = await compileMemoryDesk({ flow: recall, ...allGrants, input })
  assert.equal(plan.agent, 'desk')
})

void test('AC-62: paths outside the input and paths the input does not hold read nothing untrusted', () => {
  const input = stampInputTrust({
    type: 'object',
    properties: { body: { type: 'string' }, deep: { $ref: '#/$defs/x' } },
  })
  assert.equal(readsUntrusted(input, 'actor.id'), false)
  assert.equal(readsUntrusted(input, 'input.missing'), false)
  assert.equal(readsUntrusted(input, 'input.body.length'), true)
  assert.equal(readsUntrusted(input, 'input.deep'), true)
  assert.equal(readsUntrusted(input, 'input.deep.inner'), true)
  const held = (field: Record<string, unknown>): boolean =>
    readsUntrusted({ type: 'object', properties: { field } }, 'input')
  assert.equal(held({ type: 'array', items: { type: 'string', untrusted: true } }), true)
  assert.equal(held({ anyOf: [{ type: 'number' }, { type: 'string', untrusted: true }] }), true)
  assert.equal(held({ type: 'array', items: { type: 'number' } }), false)
})

void test('AC-68: text under a loose pattern or a format that is not an id is free text and untrusted', () => {
  const stamped = stampInputTrust({
    type: 'object',
    properties: {
      any: { type: 'string', pattern: '.*' },
      anchoredAny: { type: 'string', pattern: '^.*$' },
      notX: { type: 'string', pattern: '^[^x]+$' },
      words: { type: 'string', pattern: '^\\S+$' },
      email: { type: 'string', format: 'email', pattern: '^[a-z]+@[a-z]+$' },
      link: { type: 'string', format: 'uri' },
      ulid: { type: 'string', format: 'ulid' },
      ref: { type: 'string', pattern: '^r-[0-9]+$' },
      dotted: { type: 'string', pattern: '^v[0-9]+\\.[0-9]+$' },
    },
  })
  for (const name of ['any', 'anchoredAny', 'notX', 'words', 'email', 'link']) {
    assert.equal(field(stamped, name).untrusted, true, name)
  }
  for (const name of ['id', 'ulid', 'ref', 'dotted']) {
    assert.equal(field(stamped, name).untrusted, undefined, name)
  }
})

void test('AC-68: an id format whose pattern is loose is free text and untrusted', () => {
  const stamped = stampInputTrust({
    type: 'object',
    properties: {
      looseId: { type: 'string', format: 'uuid', pattern: '^.*$' },
      eitherId: { type: 'string', format: 'ulid', pattern: '^[0-9A-Z]{26}$|^x$' },
      zodUuid: {
        type: 'string',
        format: 'uuid',
        pattern: '^([0-9a-fA-F]{8}-[0-9a-fA-F]{4}|00000000-0000)$',
      },
    },
  })
  assert.equal(field(stamped, 'looseId').untrusted, true)
  assert.equal(field(stamped, 'eitherId').untrusted, true)
  assert.equal(field(stamped, 'zodUuid').untrusted, undefined)
})

void test('AC-68: an id pattern with a top-level alternative or escaped whitespace is untrusted', () => {
  const patterns: Readonly<Record<string, string>> = {
    either: '^[a-z]+$|^[0-9]+$',
    spaceClass: '^[a-z\\s]+$',
    escapedSpace: '^[a-z]+\\ [a-z]+$',
    tab: '^[a-z]+\\t[a-z]+$',
  }
  const properties = Object.fromEntries(
    Object.entries(patterns).map(([name, pattern]) => [name, { type: 'string', pattern }]),
  )
  const stamped = stampInputTrust({ type: 'object', properties })
  for (const name of Object.keys(patterns)) {
    assert.equal(field(stamped, name).untrusted, true, name)
  }
  const grouped = stampInputTrust({
    type: 'object',
    properties: {
      code: { type: 'string', pattern: '^(a|b)-[0-9]+$' },
      set: { type: 'string', pattern: '^[|a-z]+$' },
    },
  })
  assert.equal(field(grouped, 'code').untrusted, undefined)
  assert.equal(field(grouped, 'set').untrusted, undefined)
})
