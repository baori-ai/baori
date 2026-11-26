import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { dirname, join } from 'node:path'
import { PassThrough } from 'node:stream'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'

import { TOOL_NAMES } from '../src/index.js'
import { insideProjectModules, realParts, serve, start } from '../src/server.js'
import { deps, fixItFetch, project } from './mcp-support.js'

interface Frame {
  id: unknown
  result?: Record<string, unknown>
  error?: { code: number }
}

/** Runs one session over the lines given and returns every frame the server wrote to stdout. */
async function session(lines: readonly string[], raw = false): Promise<Frame[]> {
  const input = new PassThrough()
  const out: string[] = []
  const made = deps(project(), fixItFetch(() => 0).fetch, { releases: [], rollbacks: [] })
  const done = serve({ input, write: (frame) => out.push(frame), deps: made })
  for (const line of lines) input.write(raw ? line : `${line}\n`)
  input.end()
  await done
  return out.map((line) => JSON.parse(line) as Frame)
}

const call = (id: number, method: string, params?: unknown): string =>
  JSON.stringify({ jsonrpc: '2.0', id, method, ...(params === undefined ? {} : { params }) })

// @obligation UE-36
void test('UE-36: initialize answers the pinned protocol version and tools/list names exactly TOOL_NAMES', async () => {
  const frames = await session([
    call(1, 'initialize', { protocolVersion: '2024-11-05', capabilities: {}, clientInfo: {} }),
    JSON.stringify({ jsonrpc: '2.0', method: 'notifications/initialized' }),
    call(2, 'tools/list'),
    call(3, 'ping'),
  ])
  assert.equal(frames.length, 3)
  assert.equal(frames[0]?.result?.protocolVersion, '2025-06-18')
  const tools = frames[1]?.result?.tools as { name: string }[]
  assert.deepEqual(
    tools.map((one) => one.name),
    [...TOOL_NAMES],
  )
  assert.deepEqual(frames[2]?.result, {})
})

// @obligation UE-36
void test('UE-36: tools/call runs a tool; bad params, unknown tools and unknown methods are protocol errors', async () => {
  const frames = await session([
    call(1, 'tools/call', { name: 'fix_it_tries', arguments: {} }),
    call(2, 'tools/call', { name: 'nothing' }),
    call(3, 'tools/call', {}),
    call(4, 'initialize', {}),
    call(5, 'resources/list'),
    call(6, 'tools/call', { name: 'status', arguments: { extra: 1 } }),
  ])
  const content = frames[0]?.result?.content as { text: string }[]
  assert.equal((JSON.parse(content[0]?.text ?? '') as { failedTries: number }).failedTries, 0)
  assert.deepEqual(
    frames.slice(1).map((one) => one.error?.code),
    [-32602, -32602, -32602, -32601, -32602],
  )
})

// @obligation UE-36
void test('UE-36: stdout carries frames only, in order, and a line over 1 MiB is refused without ending the session', async () => {
  const frames = await session(
    ['not json\n', `${'x'.repeat(1024 * 1024 + 5)}\n`, `${call(9, 'ping')}\n`],
    true,
  )
  assert.deepEqual(
    frames.map((one) => one.error?.code ?? 'ok'),
    [-32700, -32600, 'ok'],
  )
  assert.equal(frames[2]?.id, 9)
})

// @obligation UE-36
// @obligation AC-50
void test('UE-36: the server refuses to start from a project node_modules path and starts anywhere else', async () => {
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
  assert.equal(insideProjectModules('/work/app/tools/baori-mcp.js', exists), false)
  const errors: string[] = []
  const made = deps(project(), fixItFetch(() => 0).fetch, { releases: [], rollbacks: [] })
  const options = {
    projectRoot: '/work/app',
    stdin: new PassThrough(),
    stdout: () => assert.fail('nothing goes to stdout'),
    stderr: (text: string) => errors.push(text),
    exists,
    deps: made,
  }
  const refused = await start({
    ...options,
    file: '/work/app/node_modules/.bin/baori-mcp',
    realPath: () => '/work/app/node_modules/@baori/mcp/bin/baori-mcp.js',
  })
  assert.equal(refused, 1)
  assert.match(errors.join(''), /will not start from inside a project node_modules/u)
  const linked = await start({
    ...options,
    file: '/work/app/node_modules/.bin/x',
    realPath: () => '/opt/baori-mcp.js',
  })
  assert.equal(linked, 1)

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

// @obligation UE-36
void test('UE-36: the real baori/api and the bin file are in place', async () => {
  const here = dirname(fileURLToPath(import.meta.url))
  const bin = readFileSync(join(here, '../bin/baori-mcp.js'), 'utf8')
  assert.match(bin, /^#!\/usr\/bin\/env node/u)
  assert.match(bin, /start\(/u)
  const real = await import('baori/api')
  for (const name of [
    'release',
    'rollback',
    'status',
    'readServerRecord',
    'roadClientFor',
    'buildGuard',
  ])
    assert.equal(typeof (real as Record<string, unknown>)[name], 'function', name)
  const errors: string[] = []
  const input = new PassThrough()
  const running = start({
    file: '/usr/lib/node_modules/@baori/mcp/bin/baori-mcp.js',
    realPath: (file) => file,
    exists: () => false,
    projectRoot: project(false),
    stdin: input,
    stdout: () => undefined,
    stderr: (text) => errors.push(text),
  })
  input.end(call(1, 'tools/call', { name: 'status' }))
  assert.equal(await running, 0)
  assert.deepEqual(errors, [])
})

// @obligation UE-36
void test('UE-36: a real release through the MCP reaches the guard build baori/api offers', async () => {
  const real = await import('baori/api')
  const parts = realParts()
  assert.equal(parts.api, real)
  assert.equal(parts.seams.buildGuard, real.buildGuard)
  assert.equal(real.buildGuard.name, 'buildGuard')
  const reached: unknown[] = []
  const made = {
    ...deps(project(), fixItFetch(() => 0).fetch, { releases: [], rollbacks: [] }),
    api: {
      ...real,
      release: (
        options: Parameters<typeof real.release>[0],
        io: Parameters<typeof real.release>[1],
        seams: Parameters<typeof real.release>[2],
      ) => {
        reached.push(seams.buildGuard)
        return real.release(options, io, seams)
      },
    },
    seams: { ...parts.seams, fetch: fixItFetch(() => 0).fetch },
  }
  const input = new PassThrough()
  const frames: string[] = []
  const done = serve({ input, write: (frame) => frames.push(frame), deps: made })
  input.end(
    `${JSON.stringify({ jsonrpc: '2.0', id: 1, method: 'tools/call', params: { name: 'release', arguments: {} } })}\n`,
  )
  await done
  assert.deepEqual(reached, [real.buildGuard])
  assert.equal(frames.length, 1)
})
