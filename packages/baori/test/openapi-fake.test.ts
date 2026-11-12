import assert from 'node:assert/strict'
import { test } from 'node:test'

import { checkValue, type ConnectorTools } from '@baori/contract'

import { compileAgent, tool } from '../src/index.js'
import { toolsTable } from '../src/connectors/compile-tools.js'
import { connectorAnswer, useAnswers } from '../src/connectors/fakes/answer.js'
import { exampleOf } from '../src/connectors/openapi/example.js'
import { openapiTools } from '../src/connectors/openapi/operations.js'
import { readSpec } from '../src/connectors/openapi/read-spec.js'
import { withAnswer, writeAnswers } from '../src/connectors/recorded.js'
import { setToolTable } from '../src/connectors/tool-table.js'
import { resetFakes, Tool } from '../src/testing/index.js'
import { startWorker } from '../src/worker/index.js'
import { deskProject } from './connectors/desk-support.js'
import { writeTicket } from './connectors/ticket.js'
import { post } from './worker-support.js'

const ticket = { id: 'T-1', subject: 'text', open: false, notes: ['text'], owner: 'text' }

function deskTable(root: string): ConnectorTools {
  return toolsTable(openapiTools(readSpec(root, 'desk', 'specs/desk.json'), {}))
}

void test('AC-39: the schema-derived answer of each tool validates against its own output schema', async () => {
  const project = deskProject()
  try {
    await Promise.resolve()
    const table = deskTable(project.root)
    setToolTable(table)
    useAnswers(project.root)
    for (const [name, made] of Object.entries(table.tools)) {
      const { output, source } = await connectorAnswer(name, {})
      assert.equal(source, 'example')
      assert.deepEqual(checkValue(made.output, output), { ok: true, value: output })
    }
    assert.deepEqual((await connectorAnswer('desk/get-ticket', { id: 'T-9' })).output, ticket)
    assert.deepEqual((await connectorAnswer('desk/close-ticket', { id: 'T-9' })).output, {})
  } finally {
    setToolTable(undefined)
    project.drop()
  }
})

void test('AC-39: a recorded answer for the same call wins over the schema-derived one', async () => {
  const project = deskProject()
  try {
    await Promise.resolve()
    const table = deskTable(project.root)
    setToolTable(table)
    useAnswers(project.root)
    const hash = table.tools['desk/get-ticket']?.hash ?? ''
    const answer = { id: 'T-9', subject: 'Late parcel' }
    const kept = { tool: 'get-ticket', hash, input: { id: 'T-9' }, answer }
    writeAnswers(project.root, withAnswer('desk', undefined, kept))
    assert.deepEqual(connectorAnswer('desk/get-ticket', { id: 'T-9' }), {
      output: answer,
      source: 'recorded',
    })
    assert.equal((await connectorAnswer('desk/get-ticket', { id: 'T-1' })).source, 'example')
  } finally {
    setToolTable(undefined)
    project.drop()
  }
})

const cases: readonly (readonly [string, object, unknown])[] = [
  ['its example', { type: 'string', example: 'T-1', default: 'x', enum: ['a', 'T-1'] }, 'T-1'],
  ['the first of its examples', { type: 'string', examples: ['a', 'b'], default: 'x' }, 'a'],
  ['its default', { type: 'integer', default: 3, enum: [1, 3] }, 3],
  ['its const', { const: 'only' }, 'only'],
  ['its first enum value', { type: 'string', enum: ['low', 'high'] }, 'low'],
  ['a null example', { type: ['string', 'null'], example: null }, null],
  ['a string of the least length', { type: 'string', minLength: 6 }, 'textxx'],
  ['a date and time', { type: 'string', format: 'date-time' }, '2026-01-01T00:00:00Z'],
  ['a string of a format with no example', { type: 'string', format: 'password' }, 'text'],
  ['zero', { type: 'number' }, 0],
  ['its least number', { type: 'integer', minimum: 5 }, 5],
  ['the number after an exclusive least', { type: 'integer', exclusiveMinimum: 5 }, 6],
  ['half after an exclusive least', { type: 'number', exclusiveMinimum: 1 }, 1.5],
  ['a number under its most', { type: 'integer', maximum: -3 }, -3],
  ['a number under an exclusive most', { type: 'integer', exclusiveMaximum: -3 }, -4],
  ['zero under a most above it', { type: 'number', maximum: 9, exclusiveMaximum: 9 }, 0],
  ['false', { type: 'boolean' }, false],
  ['null', { type: 'null' }, null],
  ['the type that is not null', { type: ['null', 'integer'] }, 0],
  ['one item', { type: 'array', items: { type: 'string' } }, ['text']],
  ['its least items', { type: 'array', minItems: 2, items: { type: 'boolean' } }, [false, false]],
  ['no item when none is described', { type: 'array' }, []],
  [
    'every field it names',
    { properties: { a: { type: 'string' }, b: {} } },
    { a: 'text', b: null },
  ],
  ['an empty object', { type: 'object' }, {}],
  ['its first choice', { oneOf: [{ type: 'integer' }, { type: 'string' }] }, 0],
  ['its first of any', { anyOf: [{ type: 'boolean' }] }, false],
  [
    'all its parts together',
    {
      allOf: [
        { properties: { a: { type: 'string' } } },
        { properties: { b: { type: 'integer' } } },
      ],
    },
    { a: 'text', b: 0 },
  ],
]

void test('AC-39: an example is the stated value, else one fixed value for the type, and the schema accepts it', () => {
  for (const [what, schema, expected] of cases) {
    const made = exampleOf(schema)
    assert.deepEqual(made, expected, what)
    assert.equal(checkValue(schema, made).ok, true, what)
    assert.deepEqual(exampleOf(schema), made)
  }
  assert.equal(exampleOf(7), null)
  const odd = { type: 'string', format: 'odd' }
  assert.equal(exampleOf(odd), 'text')
  assert.equal(checkValue(odd, 'text').ok, false)
  const nested = (depth: number): object =>
    depth === 0 ? { type: 'string' } : { type: 'array', items: nested(depth - 1) }
  assert.equal(JSON.stringify(exampleOf(nested(20))).includes('text'), false)
  const choice = (depth: number): object =>
    depth === 0 ? { type: 'string' } : { oneOf: [choice(depth - 1)] }
  assert.equal(exampleOf(choice(20)), null)
})

void test("AC-52: on fakes a test's own fake answers first, then the recorded answer, then the schema-derived values", async () => {
  const project = deskProject()
  try {
    const grants = { tools: ['desk/get-ticket: read'], connections: ['desk:read'] }
    const steps = `.step(tool('desk/get-ticket'))`
    writeTicket(project.root, { ...grants, steps, input: '{ id: z.string() }' })
    const built = await project.build()
    assert.equal(built.code, 0, built.err)
    const plan = await compileAgent({ root: project.root, agent: 'ticket' })
    const [step] = plan.steps
    assert.ok(step.kind === 'tool')
    assert.deepEqual(
      [step.tool, step.access, step.hosts],
      ['desk/get-ticket', 'read', ['api.desk.example']],
    )
    const asked = async (): Promise<unknown> => {
      const worker = await startWorker({ root: project.root, plan, port: 0 })
      try {
        const body = {
          agent: 'ticket',
          path: 'getTicket',
          input: { id: 'T-9' },
          context: {},
          attempt: 1,
        }
        return (await post(worker, '/execute', body)).json.output
      } finally {
        await worker.stop()
      }
    }
    assert.deepEqual(await asked(), ticket)
    const hash = deskTable(project.root).tools['desk/get-ticket']?.hash ?? ''
    const answer = { id: 'T-9', subject: 'Recorded' }
    const kept = { tool: 'get-ticket', hash, input: { id: 'T-9' }, answer }
    writeAnswers(project.root, withAnswer('desk', undefined, kept))
    assert.deepEqual(await asked(), answer)
    Tool.fake(tool('desk/get-ticket'), { id: 'T-9', subject: 'From the test' })
    assert.deepEqual(await asked(), { id: 'T-9', subject: 'From the test' })
  } finally {
    resetFakes()
    project.drop()
  }
})
