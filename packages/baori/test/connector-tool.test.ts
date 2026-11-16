import assert from 'node:assert/strict'
import { existsSync, mkdtempSync, rmSync, writeFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'
import ts from 'typescript'

import type { Connections, ConnectorTools } from '@baori/contract'

import { convertSchema } from '../src/compile/convert-schema.js'
import { mcpTools, toolsTable } from '../src/connectors/compile-tools.js'
import { pinOf } from '../src/connectors/mcp/pin-file.js'
import { setToolTable } from '../src/connectors/tool-table.js'
import { toolTypesText } from '../src/connectors/tool-types.js'
import { tool, Tool } from '../src/index.js'
import { resetFakes, Tool as Fakes } from '../src/testing/index.js'
import { fakeOf } from '../src/testing/registry.js'
import { refuses } from './__fixtures__/compile.js'
import { create, search } from './connectors/support.js'

const fixtures = fileURLToPath(new URL('./__fixtures__/', import.meta.url))
const connections: Connections = {
  format: 1,
  connections: { tracker: { driver: 'mcp', settings: { read: ['search-issues'] }, env: [] } },
}
const pin = pinOf('tracker', { protocol: '2025-06-18', tools: [search, create] })
const table: ConnectorTools = toolsTable(mcpTools(connections, [pin]))

void test('tool() gives one class per name, named by the grant name, with its defaults from the table', () => {
  setToolTable(table)
  const Search = tool('tracker/search-issues')
  assert.equal(tool('tracker/search-issues'), Search)
  assert.notEqual(tool('tracker/create-issue'), Search)
  assert.equal(Search.name, 'tracker/search-issues')
  assert.equal(Reflect.get(Search, 'connection'), 'tracker')
  const made = new Search()
  assert.ok(made instanceof Tool)
  assert.deepEqual([made.key, made.title, made.access], ['searchIssues', 'Search issues', 'read'])
  assert.equal(new (tool('tracker/create-issue'))().access, 'write')
  assert.deepEqual(
    [made.secrets, made.unique, made.service, made.risk],
    [[], [], undefined, undefined],
  )
  assert.deepEqual([made.tries, made.backoff, made.timeout], [undefined, undefined, undefined])
  assert.equal(Reflect.get(made, 'reconcile'), undefined)
})

void test('the schemas of a connector tool validate by the contract and convert to themselves', async () => {
  setToolTable(table)
  const { input, output } = new (tool('tracker/search-issues'))()
  const standard = input['~standard']
  assert.deepEqual(await standard.validate({ query: 'late' }), { value: { query: 'late' } })
  const refused = await standard.validate({})
  assert.match(String(refused.issues?.[0]?.message), /query/)
  const owner = { cls: 'Search', property: 'input' }
  assert.deepEqual(convertSchema(input, owner, 'input'), search.inputSchema)
  assert.deepEqual(convertSchema(output, owner, 'output'), search.outputSchema)
})

void test('AC-10: a connector tool schema converts to draft-2020-12 and refuses another target by name', () => {
  setToolTable(table)
  const { input, output } = new (tool('tracker/search-issues'))()
  const { jsonSchema } = input['~standard'] as unknown as {
    jsonSchema: Record<'input', (options: { target: string }) => object>
  }
  const convertTo = (target: string): object => {
    try {
      return jsonSchema.input({ target })
    } catch (error) {
      throw new Error(`Search.input: ${(error as Error).message}`, { cause: error })
    }
  }
  assert.deepEqual(convertTo('draft-2020-12'), search.inputSchema)
  assert.throws(() => convertTo('openapi-3.0'), /Search\.input: .*not to openapi-3\.0/)
  assert.throws(() => convertTo('draft-07'), /Search\.input: .*not to draft-07/)
  assert.deepEqual(
    convertSchema(output, { cls: 'Search', property: 'output' }, 'output'),
    search.outputSchema,
  )
})

void test('a name the table does not hold is a sentence naming the connection and the build', async () => {
  const construct = (name: string) => Promise.resolve().then(() => new (tool(name))())
  setToolTable(table)
  assert.equal(
    await refuses(construct('tracker/close-issue'), 'connector-tool-unknown'),
    'tool("tracker/close-issue") names a connector tool the build does not know. Connection ' +
      'tracker has tracker/create-issue, tracker/search-issues. Name a tool as ' +
      '<connection>/<tool>, run baori build, and read the names in .baori/tools.d.ts.',
  )
  assert.match(
    await refuses(construct('desk/create-ticket'), 'connector-tool-unknown'),
    /The build knows no tool of connection "desk"\./,
  )
  setToolTable(undefined)
  await refuses(construct('tracker/search-issues'), 'connector-tool-unknown')
})

void test('AC-52: Tool.fake takes tool() and registers the fake under the grant name', () => {
  setToolTable(undefined)
  Fakes.fake(tool('tracker/search-issues'), () => ({ issues: ['one'] }))
  assert.notEqual(fakeOf('tool', 'tracker/search-issues'), undefined)
  resetFakes()
})

const flow = (name: string, read: string): string =>
  `import { z } from 'zod'\nimport { Agent, tool, type AgentFlow } from 'baori'\n\n` +
  'export default class Ticket extends Agent {\n' +
  '  override readonly input = z.strictObject({ query: z.string() })\n' +
  '  override readonly output = z.object({ first: z.string() })\n' +
  '  override flow(): AgentFlow {\n' +
  `    return this.step(tool('${name}')).output((c) => ({ first: ${read} }))\n  }\n}\n`

function problemsOf(root: string, source: string): string[] {
  writeFileSync(join(root, 'Ticket.ts'), source)
  const program = ts.createProgram([join(root, 'Ticket.ts'), join(root, 'tools.d.ts')], {
    strict: true,
    noEmit: true,
    skipLibCheck: true,
    target: ts.ScriptTarget.ES2023,
    module: ts.ModuleKind.NodeNext,
    moduleResolution: ts.ModuleResolutionKind.NodeNext,
    paths: { baori: [join(fixtures, '../../src/index.ts')] },
  })
  return ts
    .getPreEmitDiagnostics(program)
    .map((problem) => ts.flattenDiagnosticMessageText(problem.messageText, ' '))
}

void test('AC-53: a known name typechecks with its types from tools.d.ts and an unknown name does not', () => {
  const root = mkdtempSync(join(fixtures, 'tmp-'))
  try {
    writeFileSync(join(root, 'tools.d.ts'), toolTypesText(table))
    const known = flow('tracker/search-issues', "c.searchIssues.issues[0] ?? ''")
    assert.deepEqual(problemsOf(root, known), [])
    const [wrongName] = problemsOf(root, flow('tracker/close-issue', "''"))
    assert.match(String(wrongName), /"tracker\/close-issue"' is not assignable/)
    const [wrongField] = problemsOf(
      root,
      flow('tracker/search-issues', 'c.searchIssues.issues.total'),
    )
    assert.match(String(wrongField), /'total' does not exist/)
    assert.equal(existsSync(join(root, 'app/tools')), false)
  } finally {
    rmSync(root, { recursive: true, force: true })
  }
})
