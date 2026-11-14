import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

import { catalogCodes } from '../src/index.js'
import { connectorCodes } from '../src/errors/connectors/codes.js'

const docs = join(import.meta.dirname, '../../../docs/modules')
const framework = readFileSync(join(docs, 'framework/error-catalog.md'), 'utf8')
const guard = readFileSync(join(docs, 'guard/error-catalog.md'), 'utf8')

const rowOf = (code: string): string[] =>
  (framework.split('\n').find((line) => line.startsWith(`| \`${code}\``)) ?? '')
    .split('|')
    .slice(1, -1)
    .map((cell) => cell.trim())

void test('AC-50: every connector stop sentence has a code in the list and a catalog row with its cause and fix', () => {
  for (const code of connectorCodes) {
    assert.ok(catalogCodes.includes(code), `${code} is not in the codes list`)
    const [named, sentence = '', cause = '', fix = ''] = rowOf(code)
    assert.equal(named, `\`${code}\``, `${code} has no row in the framework error catalog`)
    assert.ok(sentence.startsWith('`') && sentence.length > 20, `${code} states no sentence`)
    assert.ok(cause.length > 10, `${code} states no cause`)
    assert.ok(fix.length > 5, `${code} states no fix`)
  }
})

void test('AC-50: the stop sentences of the guard have a row in the guard error catalog', () => {
  const sentences = [
    'the connector tool is refused: tool <name> is not among the compiled tools',
    'the connector tool is refused: the plan runs tool <name> as a <access>',
    'the connector tool is refused: tool <name> was given an input its schema refuses',
    'the guard cannot call this tool live: tool <name> of connection <connection>',
    'the server answered tool <tool> with an error, in its own words, which are not trusted',
    'the server no longer takes this call as pinned',
  ]
  for (const sentence of sentences) {
    const row = guard.split('\n').find((line) => line.startsWith('|') && line.includes(sentence))
    assert.ok(row !== undefined && row.split('|').length >= 5, `no guard catalog row: ${sentence}`)
  }
})
