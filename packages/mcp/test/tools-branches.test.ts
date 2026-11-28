import assert from 'node:assert/strict'
import { copyFileSync, mkdirSync, rmSync } from 'node:fs'
import { join } from 'node:path'
import { after, test } from 'node:test'

import { conformanceProblems, outputShapeOf, problemOf, type Snapshot } from '../src/index.js'
import { resultProblems } from '../src/standard/conformance-results.js'
import { callTool, type ToolDeps } from '../src/tools.js'
import { printedBy } from '../src/tools/commands.js'
import { defineTool, failed, hintsOf } from '../src/tools/define.js'
import { pageOf } from '../src/tools/paging.js'
import { docsSource, project, toolDeps, removeProjects } from './tools/tool-support.js'

const root = project()
after(removeProjects)

void test('the shape check names the first field that does not fit', () => {
  const shape = {
    type: 'object',
    properties: {
      word: { type: 'string', minLength: 2, maxLength: 3, pattern: '^[a-z]+$' },
      count: { type: 'integer', minimum: 1, maximum: 5 },
      kind: { type: 'string', enum: ['a', 'b'] },
      list: { type: 'array', items: { type: 'number' } },
      free: { type: 'array' },
    },
    required: ['word'],
  }
  assert.equal(problemOf(shape, { word: 'ab', extra: true, free: [1] }), undefined)
  assert.equal(problemOf(shape, {}), 'word is missing')
  assert.equal(problemOf(shape, { word: 'a' }), 'word is too short')
  assert.equal(problemOf(shape, { word: 'abcd' }), 'word is too long')
  assert.equal(problemOf(shape, { word: 'AB' }), 'word is not in the right form')
  assert.equal(problemOf(shape, { word: 'ab', count: 0 }), 'count is too small')
  assert.equal(problemOf(shape, { word: 'ab', count: 6 }), 'count is too large')
  assert.equal(problemOf(shape, { word: 'ab', count: 1.5 }), 'count must be a integer')
  assert.equal(problemOf(shape, { word: 'ab', kind: 'c' }), 'kind is not one of the allowed values')
  assert.equal(problemOf(shape, { word: 'ab', list: [1, 'x'] }), 'list.1 must be a number')
  assert.equal(problemOf(shape, null), 'the value must be a object')
  assert.equal(problemOf({}, null), undefined)
})

void test('a tool outside the table, a word that is not an action and an unknown error code are refused', () => {
  const run = (): Promise<never> => Promise.reject(new Error('never'))
  assert.throws(() => defineTool({ name: 'made_up', description: 'x', run }), /tool-names\.json/u)
  assert.throws(() => hintsOf('project_go'), /action word/u)
  assert.throws(() => failed('no_such_code', 'x'), /error table/u)
  assert.throws(() => outputShapeOf('output-schemas.json#/nothing'), /No output shape/u)
  assert.equal(hintsOf('docs_search', true).openWorldHint, true)
})

void test('paging refuses a cursor past the end of its list', () => {
  const first = pageOf([1, 2, 3], { list: 'n' }, 2) ?? { items: [] }
  assert.deepEqual(first.items, [1, 2])
  const shorter = pageOf([1], { list: 'n', cursor: first.next_cursor }, 2)
  assert.equal(shorter, undefined)
})

void test('the command tools pass each optional flag on and a thrown value still becomes printed lines', async () => {
  const deps: ToolDeps = toolDeps(root)
  const created = await callTool(deps, 'app_create', { draft: 'd.json', folder: 'shop' })
  assert.equal(created.structuredContent.command, 'baori create shop --draft d.json')
  const saved = await callTool(deps, 'case_save', {
    file: 'c.yaml',
    made_up_of: 'case-1',
    host: 'claude',
  })
  assert.equal(
    saved.structuredContent.command,
    'baori case:add c.yaml --made-up-of case-1 --host claude',
  )
  const tested = await callTool(deps, 'test_run', { scale: true })
  assert.equal(tested.structuredContent.command, 'baori test --scale')
  const thrown = await printedBy(
    {
      ...deps,
      api: {
        ...deps.api,
        explainAgentOf: () => {
          // eslint-disable-next-line @typescript-eslint/only-throw-error -- a thrown value that is not an Error
          throw 'plain'
        },
      },
    },
    'explain',
    [],
  )
  assert.deepEqual(thrown, { exitCode: 1, out: [], err: ['plain'] })
})

void test('the check reports a result with no content, a proposal with no next step and a missing hint set', () => {
  assert.equal(resultProblems({ tool: 'x_list' }, undefined)[0]?.rule, 'described-shape')
  assert.equal(
    resultProblems({ tool: 'x_list', isError: true }, undefined)[0]?.rule,
    'stable-errors',
  )
  const proposal = resultProblems(
    { tool: 'release_propose', structuredContent: { tool: 'release_propose' } },
    { name: 'release_propose', outputSchema: { type: 'object' } },
  )
  assert.deepEqual(
    proposal.map((one) => one.message),
    ['a proposal has no next step'],
  )
  const bare: Snapshot = {
    revision: '2025-06-18',
    tools: [{ name: 'docs_search' }],
    toolsPaged: true,
    results: [],
    badCursor: { 'tools/list': 'cursor_invalid' },
  }
  const rules = conformanceProblems(bare).map((one) => one.rule)
  for (const rule of [
    'pinned-revision',
    'one-action',
    'described-shape',
    'four-hints',
    'paged-lists',
  ])
    assert.ok(rules.includes(rule), rule)
})

void test('the read tools fall back when a server count fails, a seam is missing or the docs source breaks', async () => {
  const deps = toolDeps(root)
  const failing: ToolDeps = {
    ...deps,
    seams: { buildGuard: deps.seams.buildGuard, fetch: () => Promise.reject(new Error('offline')) },
  }
  const status = await callTool(failing, 'project_status', {})
  assert.equal(status.structuredContent.failed_tries, undefined)
  const band = await callTool(failing, 'band_state_read', {})
  assert.equal(band.structuredContent.exit_code, 0)
  const unconnected = await callTool(toolDeps(project(false)), 'fix_try_list', {})
  assert.deepEqual(unconnected.structuredContent.tries, [
    { environment: 'staging', failed_tries: 0, limit: 3, stopped: false },
  ])
  const broken: ToolDeps = {
    ...deps,
    docs: {
      ...docsSource(),
      readKey: () => {
        throw new Error('disk')
      },
    },
  }
  const docs = await callTool(broken, 'docs_search', { query: 'x' })
  assert.equal(docs.structuredContent.code, 'internal_error')
  const plain = await callTool(deps, 'connector_write', { driver: 'plainco' })
  assert.equal(plain.structuredContent.folder, 'connector-plainco')
})

void test('environment_list reads the environments file with its expiry, and run_log_list reads one named run', async () => {
  const folder = project()
  try {
    const fixture = join(
      import.meta.dirname,
      '../../contract/conformance/environments/pass/branches-and-tags.json',
    )
    mkdirSync(join(folder, '.baori/config'), { recursive: true })
    copyFileSync(fixture, join(folder, '.baori/config/environments.json'))
    const listed = await callTool(toolDeps(folder), 'environment_list', {})
    assert.equal(listed.structuredContent.from_file, true)
    assert.deepEqual((listed.structuredContent.environments as unknown[])[2], {
      name: 'feature-invoice-bot',
      rules: 'test',
      expires_after_days: 14,
    })
    const run = await callTool(toolDeps(folder), 'run_log_list', {
      environment: 'qa',
      run_id: 'run-1',
    })
    assert.equal(run.structuredContent.environment, 'staging')
  } finally {
    rmSync(folder, { recursive: true, force: true })
  }
})
