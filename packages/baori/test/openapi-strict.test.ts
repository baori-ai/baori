import assert from 'node:assert/strict'
import { join } from 'node:path'
import { test } from 'node:test'

import { checkValue } from '@baori/contract'

import { operationsOf, toolOf } from '../src/connectors/openapi/operations.js'
import { readSpec } from '../src/connectors/openapi/read-spec.js'

const repo = join(import.meta.dirname, '../../..')
const specs: readonly (readonly [string, string, string])[] = [
  ['packages/connector-slack', 'slack', 'openapi.json'],
  ['packages/connector-stripe', 'stripe', 'openapi.json'],
  ['test/__fixtures__/connector-desk', 'desk', 'specs/desk.json'],
]

void test('AC-10: every shipped connector and desk.json tool schema compiles through checkValue in strict mode', () => {
  for (const [folder, connection, file] of specs) {
    const spec = readSpec(join(repo, folder), connection, file)
    const operations = operationsOf(spec)
    assert.ok(operations.length > 0, folder)
    for (const operation of operations) {
      const tool = toolOf(connection, 'tool', operation)
      for (const schema of [tool.input, tool.output]) {
        const result = checkValue(schema, null)
        const unreadable = result.ok
          ? []
          : result.problems.filter(({ message }) => message.startsWith('the schema itself'))
        assert.deepEqual(unreadable, [], `${folder} ${operation.method} ${operation.path}`)
      }
    }
  }
})
