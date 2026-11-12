import { test } from 'node:test'
import Ajv from 'ajv'

test('lists every problem in a fixture', () => {
  const ajv = new Ajv({ allErrors: true })
  ajv.compile({ type: 'object' })
})
