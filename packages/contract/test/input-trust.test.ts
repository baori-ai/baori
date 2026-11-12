import { test } from 'node:test'
import assert from 'node:assert/strict'
import { checkPlan, checkValue, schemas } from '../src/index.js'

const input = {
  type: 'object',
  required: ['customerId', 'body'],
  additionalProperties: false,
  properties: {
    customerId: { type: 'string' },
    body: { type: 'string', dataClass: 'personal', untrusted: true },
  },
}

const plan = {
  plan: 1,
  agent: 'triage',
  version: '1.0.0',
  input,
  steps: [{ id: 'classify', kind: 'code' }],
}

void test('FR-30: the plan schema documents the untrusted mark on a run input field', () => {
  const defs = schemas.plan.$defs as Record<string, { description?: string }>
  assert.match(defs.schema?.description ?? '', /untrusted: true \(ruling A\)/)
})

void test('FR-30: a run input whose free-text field is marked untrusted is a valid plan', () => {
  assert.equal(checkPlan(plan).ok, true)
})

void test('FR-30: a value is checked against a schema with the untrusted mark beside dataClass', () => {
  assert.equal(checkValue(input, { customerId: 'c-42', body: 'My order has not arrived' }).ok, true)
  assert.equal(checkValue(input, { customerId: 'c-42', body: 7 }).ok, false)
})

void test('FR-30: an untrusted mark that is not true or false makes the schema unreadable', () => {
  const broken = { ...input, properties: { body: { type: 'string', untrusted: 'yes' } } }
  const result = checkValue(broken, { body: 'x' })
  assert.equal(result.ok, false)
  assert.match(result.problems[0]?.message ?? '', /cannot be read/)
})
