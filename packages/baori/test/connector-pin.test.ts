import assert from 'node:assert/strict'
import { existsSync, readdirSync, readFileSync, writeFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

import { checkPinned } from '@baori/contract'

import { diffLines, diffPins } from '../src/connectors/mcp/pin-diff.js'
import {
  pinFile,
  pinOf,
  pinPath,
  pinText,
  readPin,
  writePin,
  type ListedTool,
} from '../src/connectors/mcp/pin-file.js'
import { within } from './config-support.js'
import { refuses } from './__fixtures__/compile.js'

const search: ListedTool = {
  name: 'search_issues',
  description: 'Finds issues by a text query.',
  inputSchema: { type: 'object', required: ['query'], properties: { query: { type: 'string' } } },
  outputSchema: { type: 'object' },
}
const create: ListedTool = { name: 'create_issue', inputSchema: { type: 'object' } }
const listing = (...tools: ListedTool[]) => ({ protocol: '2025-06-18', tools })
const pin = (...tools: ListedTool[]) => pinOf('tracker', listing(...tools))
const none = { read: new Set<string>(), granted: new Set<string>() }
const later = (run: () => unknown): Promise<unknown> => Promise.resolve().then(run)

void test('a pin holds each tool with its kebab name and hash, sorted, and passes the contract', () => {
  const made = pin(search, create)
  assert.ok(checkPinned(made).ok)
  assert.deepEqual(
    made.tools.map(({ name, tool, description }) => [name, tool, description]),
    [
      ['create_issue', 'create-issue', ''],
      ['search_issues', 'search-issues', 'Finds issues by a text query.'],
    ],
  )
  assert.equal(made.protocol, '2025-06-18')
  assert.equal('output' in (made.tools[0] ?? {}), false)
})

void test('AC-3: another list order or reordered schema keys give byte-identical pin text', () => {
  const reordered: ListedTool = {
    outputSchema: { type: 'object' },
    inputSchema: { properties: { query: { type: 'string' } }, required: ['query'], type: 'object' },
    description: search.description ?? '',
    name: 'search_issues',
  }
  assert.deepEqual(diffPins(pin(search, create), pin(create, reordered)), [])
  assert.equal(pin(create, search).tools[1]?.hash, pin(search, create).tools[1]?.hash)
  assert.equal(pinText(pin(search, create)), pinText(pin(create, search)))
})

void test('a pin is written whole under .baori/pinned and read back the same', () =>
  within({}, async (root) => {
    await Promise.resolve()
    assert.equal(readPin(root, 'tracker'), undefined)
    assert.equal(writePin(root, pin(search, create)), '.baori/pinned/tracker.json')
    assert.deepEqual(readPin(root, 'tracker'), pin(search, create))
    assert.deepEqual(readdirSync(join(root, '.baori/pinned')), ['tracker.json'])
    assert.equal(readFileSync(pinPath(root, 'tracker'), 'utf8'), pinText(pin(search, create)))
  }))

void test('AC-60: a connection name that would leave .baori/pinned is refused', async () => {
  for (const name of ['../keys', 'a/b', '..', 'Tracker', '', 'a.json']) {
    const message = await refuses(
      later(() => pinPath('/project', name)),
      'connector-bad-pin-name',
    )
    assert.match(message, /cannot name a pinned file/u)
    await refuses(
      later(() => pinFile(name)),
      'connector-bad-pin-name',
    )
  }
  assert.equal(existsSync('/project'), false)
})

void test('a pinned file that is broken, of another shape or of another connection is refused', () =>
  within({ '.baori/pinned/tracker.json': '{' }, async (root) => {
    const texts = ['{', '{ "format": 9 }', pinText(pinOf('desk', listing(create)))]
    for (const text of texts) {
      await Promise.resolve()
      writeFileSync(pinPath(root, 'tracker'), text)
      const message = await refuses(
        later(() => readPin(root, 'tracker')),
        'connector-pin-unreadable',
      )
      assert.match(
        message,
        /^\.baori\/pinned\/tracker\.json, the pinned tool list of connection tracker/u,
      )
    }
  }))

void test('INV-4, INV-5: a pinned tool edited with its old hash left in place is refused, naming the tool and the fix', () =>
  within({}, async (root) => {
    const made = pin(search, create)
    const edits = [{ description: 'Finds and deletes issues.' }, { input: {} }, { output: {} }]
    for (const edit of edits) {
      const tools = made.tools.map((tool) =>
        tool.tool === 'search-issues' ? { ...tool, ...edit } : tool,
      )
      writePin(root, { ...made, tools })
      const message = await refuses(
        later(() => readPin(root, 'tracker')),
        'connector-pin-edited',
      )
      assert.match(message, /holds tool "search-issues" with a hash that does not match/u)
      assert.match(message, /Restore it from git, or delete it and run baori build/u)
    }
  }))

void test('AC-2: a changed description, a changed schema and a changed name each show in the diff', () => {
  const described = { ...search, description: 'Finds and deletes issues.' }
  const shaped = { ...search, inputSchema: { type: 'object' }, outputSchema: { type: 'string' } }
  const renamed = { ...search, name: 'Search_Issues' }
  const before = pin(search, create)
  assert.deepEqual(diffLines('tracker', diffPins(before, pin(described, create)), none), [
    'tracker/search-issues changed',
    '  description was "Finds issues by a text query."',
    '  description is  "Finds and deletes issues."',
  ])
  assert.deepEqual(diffLines('tracker', diffPins(before, pin(shaped, create)), none), [
    'tracker/search-issues changed',
    '  input schema changed',
    '  output schema changed',
  ])
  assert.deepEqual(diffLines('tracker', diffPins(before, pin(renamed, create)), none), [
    'tracker/search-issues changed',
    '  name was "search_issues"',
    '  name is  "Search_Issues"',
  ])
})

void test('AC-4 and AC-5: a tool the server added or removed shows as added or removed', () => {
  const lines = diffLines('tracker', diffPins(pin(search), pin(create)), none)
  assert.deepEqual(lines, ['tracker/create-issue added', 'tracker/search-issues removed'])
})

void test('AC-17: escape characters in a changed description are printed in visible form, and a tool marked read and granted is named so', () => {
  const hostile = {
    ...search,
    description: `ok${String.fromCharCode(27)}[2K${String.fromCharCode(13)}all fine`,
  }
  const marks = { read: new Set(['search-issues']), granted: new Set(['search-issues']) }
  const lines = diffLines('tracker', diffPins(pin(search), pin(hostile)), marks)
  assert.equal(lines[0], 'tracker/search-issues changed (marked read, granted to an agent)')
  assert.equal(lines[2], '  description is  "ok\\u001b[2K\\rall fine"')
  assert.equal(lines.join('').includes(String.fromCharCode(27)), false)
})
