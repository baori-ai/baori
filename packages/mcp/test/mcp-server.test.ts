import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { dirname, join } from 'node:path'
import { PassThrough } from 'node:stream'
import { after, test } from 'node:test'
import { fileURLToPath } from 'node:url'

import { TOOL_NAMES } from '../src/index.ts'
import { insideProjectModules, methodsOf, realParts, start } from '../src/server.ts'
import {
  call,
  project,
  session,
  toolDeps,
  type Frame,
  removeProjects,
} from './tools/tool-support.ts'

const root = project()

/** The parts of the nth frame a test reads, with nothing missing. */
function partsOf(
  frames: readonly Frame[],
  at: number,
): {
  result: Record<string, unknown>
  error: { code: number | undefined; data: Record<string, unknown> }
} {
  const frame = frames[at]
  return {
    result: frame?.result ?? {},
    error: { code: frame?.error?.code, data: frame?.error?.data ?? {} },
  }
}
after(removeProjects)

const own = {
  protocolVersion: '2025-06-18',
  capabilities: { tools: {} },
  serverInfo: { name: 'baori-mcp', version: '0.1.0' },
  instructions:
    'Reads this Baori project, proposes releases and roll backs for a person to sign, and runs the local Baori commands. No tool signs.',
}

/** What initialize answers when called straight, without the stdio framing. */
const initializeWith = (params: unknown): unknown =>
  methodsOf(toolDeps(root)).get('initialize')?.(params)

// @obligation AC-38 MS-50
void test('AC-38 (MS-50): initialize with an older protocolVersion answers with the server own revision and no error', () => {
  assert.deepEqual(initializeWith({ protocolVersion: '2024-11-05' }), own)
})

// @obligation AC-39
void test('AC-39: initialize with a newer protocolVersion answers with the server own revision and no error', () => {
  assert.deepEqual(initializeWith({ protocolVersion: '2099-01-01' }), own)
})

// @obligation AC-40
void test('AC-40: initialize with an empty protocolVersion answers with the server own revision', () => {
  assert.deepEqual(initializeWith({ protocolVersion: '' }), own)
})

// @obligation AC-40
void test('AC-40: initialize with a protocolVersion that is not a string answers with the server own revision', () => {
  assert.deepEqual(initializeWith({ protocolVersion: 20250618 }), own)
})

// @obligation AC-40
void test('AC-40: initialize with no protocolVersion field answers with the server own revision', () => {
  assert.deepEqual(initializeWith({ capabilities: {} }), own)
  assert.deepEqual(initializeWith(undefined), own)
})

// @obligation AC-40 AC-41
void test('AC-40 AC-41 (MS-50): over stdio every initialize gets the server own revision and no error, the matching one unchanged', async () => {
  const frames = await session(toolDeps(root), [
    call(1, 'initialize', { protocolVersion: '2024-11-05', capabilities: {}, clientInfo: {} }),
    call(2, 'initialize', { protocolVersion: '2025-06-18', capabilities: {}, clientInfo: {} }),
    call(3, 'initialize', {}),
    call(4, 'initialize', { protocolVersion: '' }),
    call(5, 'initialize', { protocolVersion: 7 }),
    call(6, 'initialize', { protocolVersion: '2099-01-01' }),
  ])
  assert.equal(frames.length, 6)
  for (const [at, frame] of frames.entries()) {
    assert.equal(frame.error, undefined, String(at))
    assert.deepEqual(frame.result, own, String(at))
  }
})

/** The tools/list and tools/call frames after an initialize that asked for the given revision. */
async function afterInitialize(protocolVersion: string): Promise<readonly Frame[]> {
  const frames = await session(toolDeps(root), [
    call(1, 'initialize', { protocolVersion, capabilities: {}, clientInfo: {} }),
    call(2, 'tools/list'),
    call(3, 'tools/call', { name: 'project_status', arguments: {} }),
    call(4, 'tools/call', { name: 'fix_try_list', arguments: {} }),
  ])
  return frames.slice(1)
}

// @obligation AC-42
void test('AC-42: after asking for another revision, tools/list and tools/call behave exactly as for the matching one', async () => {
  const matching = await afterInitialize('2025-06-18')
  assert.equal(matching.length, 3)
  assert.deepEqual(await afterInitialize('2024-11-05'), matching)
  assert.deepEqual(await afterInitialize('2099-01-01'), matching)
})

// @obligation AC-83
void test('AC-83 (PI-22): tools/list is paged with nextCursor and a made-up cursor is cursor_invalid', async () => {
  const deps = toolDeps(root)
  const first = partsOf(await session(deps, [call(1, 'tools/list')], 10), 0).result
  const cursor = first.nextCursor as string
  assert.equal(typeof cursor, 'string')
  const later = await session(
    deps,
    [call(2, 'tools/list', { cursor }), call(3, 'tools/list', { cursor: 'made-up' })],
    10,
  )
  const rest = partsOf(later, 0).result
  const names = [...(first.tools as { name: string }[]), ...(rest.tools as { name: string }[])]
  assert.deepEqual(
    names.map((tool) => tool.name),
    [...TOOL_NAMES],
  )
  assert.equal(rest.nextCursor, undefined)
  assert.equal(partsOf(later, 1).error.data.code, 'cursor_invalid')
  const whole = partsOf(await session(deps, [call(4, 'tools/list')]), 0).result
  assert.equal((whole.tools as unknown[]).length, TOOL_NAMES.length)
})

// @obligation AC-85
void test('AC-85 (PI-22): over the wire an old name answers tool_renamed; a never-known name is a protocol error', async () => {
  const frames = await session(toolDeps(root), [
    call(1, 'tools/call', { name: 'fix_it_tries', arguments: {} }),
    call(2, 'tools/call', { name: 'nothing' }),
    call(3, 'tools/call', {}),
    call(4, 'resources/list'),
    call(5, 'tools/call', { name: 'project_status', arguments: { extra: 1 } }),
    call(6, 'ping'),
  ])
  const renamed = partsOf(frames, 0).result
  assert.equal(renamed.isError, true)
  assert.deepEqual(renamed.structuredContent, {
    code: 'tool_renamed',
    message: 'fix_it_tries is now fix_try_list.',
    next_step: 'Call fix_try_list instead.',
  })
  assert.equal(partsOf(frames, 1).error.data.code, 'not_found')
  assert.deepEqual(
    [1, 2, 3].map((at) => partsOf(frames, at).error.code),
    [-32602, -32602, -32601],
  )
  const invalid = partsOf(frames, 4).result.structuredContent as Record<string, unknown>
  assert.equal(invalid.code, 'input_invalid')
  assert.deepEqual(partsOf(frames, 5).result, {})
})

void test('the server refuses to start from a project node_modules path and starts anywhere else', async () => {
  const projectFiles = new Set(['/work/app/package.json'])
  const exists = (path: string): boolean => projectFiles.has(path)
  assert.equal(
    insideProjectModules('/work/app/node_modules/@baori/mcp/bin/baori-mcp.js', exists),
    true,
  )
  assert.equal(
    insideProjectModules('/usr/lib/node_modules/@baori/mcp/bin/baori-mcp.js', exists),
    false,
  )
  const errors: string[] = []
  const options = {
    projectRoot: '/work/app',
    stdin: new PassThrough(),
    stdout: () => assert.fail('nothing goes to stdout'),
    stderr: (text: string) => errors.push(text),
    exists,
    deps: toolDeps(root),
  }
  const refused = await start({
    ...options,
    file: '/work/app/node_modules/.bin/baori-mcp',
    realPath: () => '/work/app/node_modules/@baori/mcp/bin/baori-mcp.js',
  })
  assert.equal(refused, 1)
  assert.match(errors.join(''), /will not start from inside a project node_modules/u)
  const out: string[] = []
  const input = new PassThrough()
  const running = start({
    ...options,
    stdin: input,
    stdout: (text) => out.push(text),
    file: '/usr/lib/node_modules/@baori/mcp/bin/baori-mcp.js',
    realPath: (file) => file,
  })
  input.end(`${call(1, 'ping')}\n`)
  assert.equal(await running, 0)
  assert.deepEqual(out, ['{"jsonrpc":"2.0","id":1,"result":{}}\n'])
})

void test('the bin file and the real baori/api are in place, and a real project_status runs on them', async () => {
  const here = dirname(fileURLToPath(import.meta.url))
  const bin = readFileSync(join(here, '../bin/baori-mcp.js'), 'utf8')
  assert.match(bin, /^#!\/usr\/bin\/env node/u)
  const real = await import('baori/api')
  assert.equal(realParts().api, real)
  assert.equal(realParts().seams.buildGuard, real.buildGuard)
  const out: string[] = []
  const errors: string[] = []
  const input = new PassThrough()
  const running = start({
    file: '/usr/lib/node_modules/@baori/mcp/bin/baori-mcp.js',
    realPath: (file) => file,
    exists: () => false,
    projectRoot: project(false),
    stdin: input,
    stdout: (text) => out.push(text),
    stderr: (text) => errors.push(text),
  })
  input.end(
    `${call(1, 'tools/call', { name: 'project_status' })}\n${'x'.repeat(1024 * 1024 + 5)}\n`,
  )
  assert.equal(await running, 0)
  assert.match(out[0] ?? '', /"connected":false/u)
  assert.match(out[1] ?? '', /-32600/u)
  assert.deepEqual(errors, [])
})
