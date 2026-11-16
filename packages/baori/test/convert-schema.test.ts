import assert from 'node:assert/strict'
import { test } from 'node:test'

import { z } from 'zod'

import type { Plan } from '@baori/contract'

import { convertSchema } from '../src/compile/convert-schema.js'
import { compile } from './__fixtures__/compile.js'

interface Shape {
  readonly required?: readonly string[]
}

const stepOf = (plan: Plan, id: string): Record<string, unknown> => {
  const found = plan.steps.find((step) => step.id === id)
  assert.ok(found, `no step ${id}`)
  return found as unknown as Record<string, unknown>
}

void test('AC-2: a .default() field is optional in every received input and required in an output', async () => {
  const plan = await compile('flows/defaults.ts', 'Defaulted')
  const agentInput = plan.input as Shape
  assert.deepEqual(agentInput.required, ['orderId'])
  assert.deepEqual((plan.output as Shape).required, ['tag'])
  const tool = stepOf(plan, 'tag')
  assert.deepEqual((tool.input as Shape).required, ['orderId'])
  assert.deepEqual((tool.output as Shape).required, ['tag'])
  const ai = stepOf(plan, 'sort')
  assert.deepEqual((ai.input as Shape).required, ['orderId'])
})

void test('AC-2: a zod input stays closed unless it is a looseObject, and other vendors keep their schema', () => {
  const owner = { cls: 'Find', property: 'input' }
  const plain = convertSchema(
    z.object({ a: z.object({ b: z.string().default('x') }) }),
    owner,
    'input',
  )
  assert.deepEqual(plain, {
    type: 'object',
    properties: {
      a: {
        type: 'object',
        properties: { b: { default: 'x', type: 'string' } },
        additionalProperties: false,
      },
    },
    required: ['a'],
    additionalProperties: false,
  })
  const loose = convertSchema(z.looseObject({ a: z.string() }), owner, 'input')
  assert.deepEqual(loose.additionalProperties, {})
  const open = { type: 'object', properties: { a: { type: 'string' } } }
  const other = { '~standard': { vendor: 'other', jsonSchema: { input: () => open } } }
  assert.deepEqual(convertSchema(other, owner, 'input'), open)
})
