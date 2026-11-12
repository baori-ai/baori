import { test } from 'node:test'
import assert from 'node:assert/strict'
import { checkValue } from '../src/index.js'

const ticket = {
  type: 'object',
  required: ['id'],
  additionalProperties: false,
  properties: { id: { type: 'string' }, email: { type: 'string', dataClass: 'personal' } },
}

void test('a value its schema accepts is given back', () => {
  const result = checkValue(ticket, { id: 'T-1', email: 'ada@example.com' })
  assert.ok(result.ok)
  assert.deepEqual(result.value, { id: 'T-1', email: 'ada@example.com' })
})

void test('AC-8: a value its schema refuses comes back with the path of its first problem', () => {
  const result = checkValue(ticket, { id: 7 })
  const problems = result.ok ? [] : result.problems
  assert.deepEqual(
    problems.map((problem) => problem.path),
    ['/id'],
  )
})

void test('the same schema checks two values in a row', () => {
  assert.ok(checkValue(ticket, { id: 'T-1' }).ok)
  assert.equal(checkValue(ticket, {}).ok, false)
})

void test('a schema that cannot be read is one problem and not a throw', () => {
  const result = checkValue({ type: 7 }, 'anything')
  assert.equal(result.ok, false)
  const [problem, ...rest] = result.problems
  assert.deepEqual(rest, [])
  assert.equal(problem?.path, '/')
  assert.match(problem.message, /^the schema itself cannot be read: /)
})
