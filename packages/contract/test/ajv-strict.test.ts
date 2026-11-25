import { test } from 'node:test'
import assert from 'node:assert/strict'

import {
  checkManifest,
  checkPlan,
  checkValue,
  contractSchemas,
  protocolSchemas,
  readerSchemas,
  schemas,
} from '../src/index.js'
import { newAjv } from '../src/validate.js'

const problemsOf = (schema: object, value: unknown): string[] => {
  const result = checkValue(schema, value)
  return result.ok ? [] : result.problems.map((problem) => problem.message)
}
const accepts = (format: string, value: string): boolean =>
  checkValue({ type: 'string', format }, value).ok

void test('AC-7: a manifest or a plan with several mistakes reports every problem at once', () => {
  const manifest = checkManifest({ name: 7, version: 'one', job: 'Two mistakes.', risk: 'low' })
  assert.ok(!manifest.ok && manifest.problems.length >= 2, JSON.stringify(manifest))
  const plan = checkPlan({ plan: 2, agent: 7, version: '1.0.0', steps: [] })
  assert.ok(!plan.ok && plan.problems.length >= 2, JSON.stringify(plan))
})

void test('AC-8: a runtime value with several faults is refused with exactly one problem', () => {
  const schema = {
    type: 'object',
    required: ['id', 'total'],
    properties: { id: { type: 'string' }, total: { type: 'number' } },
  }
  const result = checkValue(schema, { id: 7, total: 'many' })
  assert.equal(result.ok, false)
  assert.equal(result.problems.length, 1)
})

void test('AC-9: a tool schema with an unknown keyword is unreadable and names the keyword', () => {
  const [problem, ...rest] = problemsOf({ type: 'string', colour: 'blue' }, 'x')
  assert.deepEqual(rest, [])
  assert.match(problem ?? '', /^the schema itself cannot be read: .*colour/)
})

void test('AC-10: the OpenAPI example and x- keys compile under strict mode', () => {
  const schema = {
    type: 'object',
    example: { id: 'T-1' },
    'x-internal': true,
    properties: { id: { type: 'string', example: 'T-1', 'x-order': 1 } },
  }
  assert.ok(checkValue(schema, { id: 'T-1' }).ok)
  assert.deepEqual(problemsOf(schema, { id: 2 }).length, 1)
})

void test('AC-11: the listed formats are checked and an unlisted one fails at compile', () => {
  const cases: [string, string, string][] = [
    ['date-time', '2026-11-12T10:00:00Z', '12 November'],
    ['email', 'ada@example.com', 'ada at example'],
    ['uri', 'https://example.com/a', 'not a uri'],
    ['uuid', '7f1c2b8e-1d2a-4c3b-9e4f-5a6b7c8d9e0f', 'nope'],
  ]
  for (const [format, good, bad] of cases) {
    assert.equal(accepts(format, good), true, format)
    assert.equal(accepts(format, bad), false, format)
  }
  assert.ok(checkValue({ type: 'integer', format: 'int32' }, 7).ok)
  assert.equal(checkValue({ type: 'integer', format: 'int32' }, 2 ** 40).ok, false)
  const [unlisted] = problemsOf({ type: 'string', format: 'colour' }, 'blue')
  assert.match(unlisted ?? '', /^the schema itself cannot be read: .*colour/)
})

void test('AC-11: a tool schema with the standard date format compiles and checks a value', () => {
  const schema = {
    type: 'object',
    properties: { due: { type: 'string', format: 'date' } },
  }
  assert.ok(checkValue(schema, { due: '2026-11-12' }).ok)
  assert.equal(checkValue(schema, { due: '12 November' }).ok, false)
})

void test('AC-11: the standard formats ajv-formats knows are all registered', () => {
  const cases: [string, string, string][] = [
    ['date', '2026-11-12', '2026-13-45x'],
    ['time', '10:00:00Z', 'ten oclock'],
    ['duration', 'P1D', 'one day'],
    ['uri-reference', '/a/b', 'a b\\c'],
    ['uri-template', '/a/{id}', '/a/{id'],
    ['hostname', 'example.com', 'not a host'],
    ['ipv4', '192.168.0.1', '999.1'],
    ['ipv6', '::1', 'not:an:ip:x'],
    ['regex', '^a+$', '('],
    ['json-pointer', '/a/b', 'a/b'],
    ['relative-json-pointer', '0/a', '/a'],
  ]
  for (const [format, good, bad] of cases) {
    assert.equal(accepts(format, good), true, format)
    assert.equal(accepts(format, bad), false, format)
  }
})

void test('AC-11: a user schema that leaves out a type logs nothing on each check', (t) => {
  const warn = t.mock.method(console, 'warn', () => undefined)
  const log = t.mock.method(console, 'log', () => undefined)
  const schema = { properties: { id: { minLength: 1 } }, required: ['id'] }
  assert.ok(checkValue(schema, { id: 'T-1' }).ok)
  assert.ok(checkValue(schema, { id: 'T-2' }).ok)
  assert.equal(warn.mock.callCount(), 0)
  assert.equal(log.mock.callCount(), 0)
})

void test('AC-12: fast format mode still refuses a malformed date-time', () => {
  assert.equal(accepts('date-time', 'not-a-date'), false)
  assert.equal(accepts('date-time', '2026-11-12T10:00:00Z'), true)
})

void test('AC-27: every contract schema compiles under strict mode with nothing logged', () => {
  const logged: unknown[] = []
  const ajv = newAjv({
    logger: {
      log: logged.push.bind(logged),
      warn: logged.push.bind(logged),
      error: logged.push.bind(logged),
    },
  })
  for (const schema of Object.values(schemas)) {
    if (ajv.getSchema(String((schema as { $id?: string }).$id)) === undefined) ajv.addSchema(schema)
  }
  for (const schema of Object.values(schemas)) {
    assert.ok(
      ajv.getSchema(String((schema as { $id?: string }).$id)),
      String((schema as { $id?: string }).$id),
    )
  }
  assert.deepEqual(logged, [])
})

void test('AC-27: the new contract schemas, their readers and the protocol schemas compile under strict mode with nothing logged', () => {
  const logged: unknown[] = []
  const quiet = {
    log: logged.push.bind(logged),
    warn: logged.push.bind(logged),
    error: logged.push.bind(logged),
  }
  const idOf = (schema: object): string => String((schema as { $id?: string }).$id)
  const group = (all: object[]): void => {
    const ajv = newAjv({ logger: quiet })
    // The source upload is an OpenAPI document, compiled through its component schemas below.
    const documents = all.filter((schema) => !('openapi' in schema))
    for (const schema of documents) ajv.addSchema(schema)
    for (const schema of documents) assert.ok(ajv.getSchema(idOf(schema)), idOf(schema))
  }
  group([...Object.values(contractSchemas), ...Object.values(protocolSchemas)])
  group(Object.values(readerSchemas))
  assert.deepEqual(logged, [])
})
