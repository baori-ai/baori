import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

import { catalogCodes, type CatalogCode } from '../src/index.js'
import { memoryCodes } from '../src/errors/memory/codes.js'
import { kindOf } from './__fixtures__/compile.js'
import {
  allGrants,
  compileMemoryDesk,
  refusal,
  usualFlow,
  type MemoryDesk,
} from './cases/memory-support.js'

const desk = (flow: string, extra: Partial<MemoryDesk> = {}): MemoryDesk => ({
  flow,
  ...allGrants,
  ...extra,
})

void test('FR-14: memory and knowledge lines compile to memory and knowledge steps with their reads', async () => {
  const { plan } = await compileMemoryDesk(desk(usualFlow))
  assert.deepEqual(plan.memory, ['customer-notes:read', 'customer-notes:write'])
  assert.deepEqual(plan.knowledge, ['policies:read'])
  const recall = kindOf(plan, 'notes', 'memory')
  assert.equal(recall.title, 'Recall customer notes')
  assert.equal(recall.verb, 'recall')
  assert.equal(recall.memory, 'customer-notes')
  assert.equal(recall.subjectKind, 'customer')
  assert.deepEqual(recall.aboutReads, ['input.customerId'])
  assert.deepEqual(recall.fields, ['lastTopic', 'contacts', 'topics'])
  assert.equal(recall.purpose, 'Knows a returning customer.')
  assert.equal(recall.maxKb, 2)
  const search = kindOf(plan, 'policies', 'knowledge')
  assert.equal(search.set, 'policies')
  assert.deepEqual(search.forReads, ['input.question'])
  assert.equal(search.dataClass, 'internal')
  const remember = kindOf(plan, 'rememberNotes', 'memory')
  assert.deepEqual(remember.aboutReads, ['input.customerId'])
  assert.deepEqual(remember.fields, ['lastTopic'])
  assert.deepEqual(remember.increment, ['contacts'])
  assert.equal(remember.optional, true)
})

void test('AC-67: a folder string, folder(...).dataClass and source(...) all resolve as the set sources', async () => {
  const { plan } = await compileMemoryDesk(desk(usualFlow))
  assert.deepEqual(kindOf(plan, 'policies', 'knowledge').sources, [
    { kind: 'folder', location: 'knowledge/policies' },
    { kind: 'folder', location: 'knowledge/faq', dataClass: 'internal' },
    { kind: 'connection', location: 'Policies', connection: 'drive' },
  ])
})

const atSource = [
  `import { Knowledge, source } from 'BAORI'`,
  'export class Policies extends Knowledge {',
  `  override readonly purpose = 'Answers from what the shop wrote down.'`,
  `  override readonly from = source('drive', 'Policies')`,
  `  override readonly search = 'source'`,
  '}',
].join('\n')

void test('AC-34: a set asked at the source compiles search source; the index stays the default', async () => {
  const { plan } = await compileMemoryDesk(desk(usualFlow))
  assert.equal(kindOf(plan, 'policies', 'knowledge').search, undefined)
  const files = { 'app/support/knowledge/Policies.ts': atSource }
  const asked = await compileMemoryDesk(desk(usualFlow, { files }))
  assert.equal(kindOf(asked.plan, 'policies', 'knowledge').search, 'source')
})

const looser = [
  `import { Knowledge, folder } from 'BAORI'`,
  'export class Policies extends Knowledge {',
  `  override readonly dataClass = 'personal'`,
  `  override readonly from = [folder('knowledge/policies').dataClass('internal')]`,
  '}',
].join('\n')

void test('AC-67: a source looser than its set fails the build with a sentence', async () => {
  const files = { 'app/support/knowledge/Policies.ts': looser }
  const message = await refusal(
    compileMemoryDesk(desk(usualFlow, { files })),
    'knowledge-source-looser',
  )
  assert.match(
    message,
    /Policies is personal, but its source folder\('knowledge\/policies'\) says internal/,
  )
})

void test('AC-63: keepDays, maxKb and purpose are kept as numbers and a sentence; a personal field keeps 365 days', async () => {
  const notes = [
    `import { z } from 'zod'`,
    `import { Memory } from 'BAORI'`,
    'export class CustomerNotes extends Memory {',
    `  override readonly subject = 'customer'`,
    `  override readonly purpose = 'Knows a customer.'`,
    `  override readonly maxKb = 3`,
    `  override readonly shape = z.object({ name: z.string().max(80).meta({ dataClass: 'personal' }).optional() })`,
    '}',
  ].join('\n')
  const files = { 'app/support/memory/CustomerNotes.ts': notes }
  const flow = '.recall(CustomerNotes).about((c) => c.input.customerId)'
  const { plan } = await compileMemoryDesk(desk(flow, { files, knowledge: undefined }))
  const recall = kindOf(plan, 'customerNotes', 'memory')
  assert.equal(recall.keepDays, 365)
  assert.equal(recall.maxKb, 3)
})

void test('AC-63: keepDays that is not a whole number above 0 fails the build', async () => {
  const notes = `import { z } from 'zod'\nimport { Memory } from 'BAORI'\nexport class CustomerNotes extends Memory {\n  override readonly keepDays = 1.5\n  override readonly shape = z.object({})\n}\n`
  const files = { 'app/support/memory/CustomerNotes.ts': notes }
  const message = await refusal(
    compileMemoryDesk(desk('.recall(CustomerNotes)', { files, knowledge: undefined })),
    'store-bad-number',
  )
  assert.match(message, /keepDays = 1\.5, but keepDays is a whole number above 0/)
})

void test('FR-19: a memory line with a subject and no .about() fails the build; the actor is never the default', async () => {
  const message = await refusal(
    compileMemoryDesk(desk('.recall(CustomerNotes)')),
    'memory-no-about',
  )
  assert.match(
    message,
    /keeps one record per customer, but the line on line 1 .* does not say which customer/,
  )
  assert.match(message, /not even the actor/)
})

void test('FR-19: c.actor may name the subject when the flow says so', async () => {
  const flow = '.recall(CustomerNotes).about((c) => c.actor.id)'
  const { plan } = await compileMemoryDesk(desk(flow, { knowledge: undefined }))
  assert.deepEqual(kindOf(plan, 'notes', 'memory').aboutReads, ['actor.id'])
})

const refused: readonly (readonly [string, string, CatalogCode, RegExp])[] = [
  ['a search with no question', '.search(Policies)', 'knowledge-no-for', /has no question/],
  [
    '.with on a recall',
    '.recall(CustomerNotes).about((c) => c.input.customerId).with(() => ({ contacts: 1 }))',
    'memory-misplaced-part',
    /applies to a remember line, but the line is a recall/,
  ],
  [
    'an unknown field in .with',
    `.recall(CustomerNotes).about((c) => c.input.customerId).remember(CustomerNotes).with(() => ({ mood: 'x' }))`,
    'memory-field-unknown',
    /has no field mood/,
  ],
  [
    'increment on a list',
    `.recall(CustomerNotes).about((c) => c.input.customerId).remember(CustomerNotes).increment('topics')`,
    'memory-field-type',
    /needs a number/,
  ],
  [
    'append on a number',
    `.recall(CustomerNotes).about((c) => c.input.customerId).remember(CustomerNotes).append('contacts')`,
    'memory-field-type',
    /needs a list/,
  ],
]

for (const [name, flow, code, sentence] of refused) {
  void test(`FR-14: ${name} fails the build with a sentence`, async () => {
    assert.match(await refusal(compileMemoryDesk(desk(flow)), code), sentence)
  })
}

void test('FR-14: every memory and knowledge stop sentence has a code in the list and a catalog row', () => {
  const catalog = readFileSync(
    join(import.meta.dirname, '../../../docs/modules/framework/error-catalog.md'),
    'utf8',
  )
  for (const code of memoryCodes) {
    assert.ok(catalogCodes.includes(code), `${code} is not in the codes list`)
    const row = catalog.split('\n').find((line) => line.startsWith(`| \`${code}\` `)) ?? ''
    assert.ok(row.split('|').length >= 6, `${code} has no catalog row`)
  }
})
