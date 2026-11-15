import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { test } from 'node:test'

import { checkConnector } from '../src/index.js'

const example = JSON.parse(
  readFileSync(new URL('../examples/connectors/connector-mail.json', import.meta.url), 'utf8'),
) as { tools: Record<string, Record<string, unknown>> }

void test('FR-9: a mail tool may declare a composed message with its sender, and a raw message kind is refused', () => {
  assert.equal(checkConnector(example).ok, true)
  const tool = example.tools['send-message'] ?? {}
  const raw = { ...tool, message: { kind: 'raw', field: 'raw' } }
  assert.equal(checkConnector({ ...example, tools: { 'send-message': raw } }).ok, false)
})
