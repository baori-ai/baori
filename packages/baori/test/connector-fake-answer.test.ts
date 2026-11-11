import assert from 'node:assert/strict'
import { mkdirSync, realpathSync, writeFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

import type { ConnectorTools } from '@baori/contract'

import { mcpTools, toolsTable, toolsText } from '../src/connectors/compile-tools.js'
import { connectorAnswer, useAnswers } from '../src/connectors/fakes/answer.js'
import { pinOf } from '../src/connectors/mcp/pin-file.js'
import { withAnswer, writeAnswers } from '../src/connectors/recorded.js'
import { setToolTable } from '../src/connectors/tool-table.js'
import { compiledTools, connectorFiles } from '../src/connectors/tools-file.js'
import { sealedFlags } from '../src/worker/child-flags.js'
import { refuses } from './__fixtures__/compile.js'
import { within } from './config-support.js'
import { create, search } from './connectors/support.js'

const connections = {
  format: 1 as const,
  connections: { tracker: { driver: 'mcp', settings: { read: ['search-issues'] }, env: [] } },
}
const pin = pinOf('tracker', { protocol: '2025-06-18', tools: [search, create] })
const table: ConnectorTools = toolsTable(mcpTools(connections, [pin]))
const hash = table.tools['tracker/search-issues']?.hash ?? ''
const later = (run: () => unknown): Promise<unknown> => Promise.resolve().then(run)

void test('AC-24: on fakes an MCP tool answers with its recorded answer, and with the record sentence when it has none', () =>
  within({}, async (root) => {
    setToolTable(table)
    useAnswers(root)
    const kept = { tool: 'search-issues', hash, input: { query: 'late' }, answer: { issues: [] } }
    writeAnswers(root, withAnswer('tracker', undefined, kept))
    assert.deepEqual(connectorAnswer('tracker/search-issues', { query: 'late' }), {
      output: { issues: [] },
      source: 'recorded',
    })
    const message = await refuses(
      later(() => connectorAnswer('tracker/create-issue', { title: 'x' })),
      'connector-unrecorded',
    )
    assert.equal(
      message,
      'tracker/create-issue has no recorded answer for this call, so on fakes it cannot ' +
        'answer: the call was never recorded, was recorded with another input, or the tool ' +
        'changed since. Run baori connections:record tracker create-issue --input ' +
        `'<the input as JSON>' with the key of connection tracker set, then play again from ` +
        'the start.',
    )
    setToolTable(undefined)
  }))

void test('the compiled tools are read whole, and no file means a project with no connector tool', () =>
  within({}, async (root) => {
    assert.equal(compiledTools(root), undefined)
    mkdirSync(join(root, '.baori'))
    writeFileSync(join(root, '.baori/tools.json'), toolsText(table))
    assert.deepEqual(compiledTools(root), table)
    for (const text of ['{', '{ "format": 9 }']) {
      writeFileSync(join(root, '.baori/tools.json'), text)
      const message = await refuses(
        later(() => compiledTools(root)),
        'connector-tools-unreadable',
      )
      assert.equal(
        message,
        '.baori/tools.json, the compiled connector tools, cannot be read. Run baori build to ' +
          'write it again.',
      )
    }
  }))

void test('the sealed worker may read the compiled tools and the committed folder, and nothing else under .baori', () =>
  within({ 'app/x.ts': '' }, async (root) => {
    await Promise.resolve()
    const project = realpathSync(root)
    const files = connectorFiles(root)
    assert.deepEqual(files, [
      join(project, '.baori/tools.json'),
      join(project, '.baori/pinned'),
      join(project, '.baori/pinned/*'),
    ])
    const flags = sealedFlags(root, join(root, 'scratch'))
    const read = flags.filter((flag) => flag.includes('.baori'))
    assert.deepEqual(
      read,
      files.map((file) => `--allow-fs-read=${file}`),
    )
  }))
