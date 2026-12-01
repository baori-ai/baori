import assert from 'node:assert/strict'
import { afterEach, test } from 'node:test'

import type { ConnectorTools } from '@baori/contract'

import { setToolTable } from '../src/connectors/tool-table.js'
import { folder, Knowledge, source, tool } from '../src/index.js'
import { resetFakes, Tool as Fakes } from '../src/testing/index.js'
import { answerExecute } from '../src/worker/sealed/answers/execute.js'
import { Stated } from '../src/worker/sealed/failures.js'
import type { PathIndex } from '../src/worker/sealed/path-index.js'

class Handbook extends Knowledge {
  override readonly from = [
    source('sharepoint', 'drive-policies'),
    folder('knowledge/kept'),
    'knowledge/extra',
  ]
}

class Notes extends Knowledge {}

const entry = (access: 'read' | 'write') => ({
  connection: 'sharepoint',
  source: 'openapi',
  access,
  description: 'A SharePoint tool.',
  input: { type: 'object' },
  output: { type: 'object' },
  hash: `sha256:${'0'.repeat(64)}`,
})

const table = {
  format: 1,
  tools: {
    'sharepoint/delete-file': entry('write'),
    'sharepoint/download-file': entry('read'),
    'sharepoint/list-changes': entry('read'),
  },
} as unknown as ConnectorTools

const indexOf = (set: Knowledge): PathIndex =>
  ({
    agent: 'ask-the-handbook',
    steps: new Map([['answer.library', { path: 'answer.library', instance: set }]]),
    agents: new Map(),
  }) as unknown as PathIndex

const sync = (asked: unknown, set: Knowledge = new Handbook()) =>
  answerExecute(indexOf(set), {
    agent: 'ask-the-handbook',
    path: 'answer.library',
    input: asked,
    context: {},
    attempt: 1,
  })

const refusedWith =
  (pattern: RegExp, retryable = false) =>
  (error: unknown) =>
    error instanceof Stated && pattern.test(error.message) && error.retryable === retryable

afterEach(() => {
  resetFakes()
  setToolTable(undefined)
})

void test("a fakes sync runs the project's Tool.fake of a source tool on the set's knowledge step", async () => {
  setToolTable(table)
  Fakes.fake(tool('sharepoint/list-changes'), (input: { drive_id: string }) => ({
    value: [{ id: 'item-leave', name: `${input.drive_id}/leave-policy.md` }],
  }))
  const answer = await sync({
    tool: 'sharepoint/list-changes',
    input: { drive_id: 'drive-policies' },
  })
  assert.deepEqual(answer, {
    output: { value: [{ id: 'item-leave', name: 'drive-policies/leave-policy.md' }] },
    source: 'fake',
  })
})

void test('a source tool fake that throws fails the call with a sentence naming the tool', async () => {
  setToolTable(table)
  Fakes.fake(tool('sharepoint/list-changes'), () => {
    throw new Error('Access denied: the library was withdrawn')
  })
  await assert.rejects(
    sync({ tool: 'sharepoint/list-changes', input: {} }),
    refusedWith(
      /^sharepoint\/list-changes threw: Access denied: the library was withdrawn$/u,
      true,
    ),
  )
})

void test('with no project fake a source tool answers as a connector tool on fakes does', async () => {
  setToolTable(table)
  const answer = await sync({ tool: 'sharepoint/download-file', input: { item_id: 'item-leave' } })
  assert.deepEqual(answer, { output: {}, source: 'example' })
})

void test('a sync may call only a read tool of a connection the set reads', async () => {
  setToolTable(table)
  await assert.rejects(
    sync({ tool: 'drive/list-changes', input: {} }),
    refusedWith(
      /^Handbook reads no source of connection drive, so a sync of it cannot call drive\/list-changes\./u,
    ),
  )
  await assert.rejects(
    sync({ tool: 'sharepoint/list-changes', input: {} }, new Notes()),
    refusedWith(/^Notes reads no source of connection sharepoint/u),
  )
  await assert.rejects(
    sync({ tool: 'sharepoint/delete-file', input: {} }),
    refusedWith(
      /^sharepoint\/delete-file is not a read tool, so a sync of Handbook cannot call it\.$/u,
    ),
  )
})

void test('a sync that names no tool, or one the build does not know, is refused with a sentence', async () => {
  setToolTable(table)
  await assert.rejects(
    sync({ input: {} }),
    refusedWith(/^A sync of Handbook named no source tool\./u),
  )
  await assert.rejects(sync(undefined), refusedWith(/named no source tool/u))
  await assert.rejects(
    sync({ tool: 'sharepoint/move-file', input: {} }),
    refusedWith(/sharepoint\/move-file/u),
  )
})
