import assert from 'node:assert/strict'
import { readdirSync, readFileSync } from 'node:fs'
import { dirname, join } from 'node:path'
import { after, test } from 'node:test'
import { fileURLToPath } from 'node:url'

import { quoted } from '../src/handover.ts'
import { call, project, removeProjects, session, toolDeps } from './tools/tool-support.ts'

after(removeProjects)

const here = dirname(fileURLToPath(import.meta.url))

/** Every TypeScript and JavaScript file under a folder, at any depth. */
const codeFiles = (folder: string): string[] =>
  readdirSync(join(here, folder), { recursive: true, encoding: 'utf8' })
    .filter((name) => /\.(ts|js)$/u.test(name))
    .map((name) => join(here, folder, name))

const source = [...codeFiles('../src'), ...codeFiles('../bin')].map(
  (file) => [file, readFileSync(file, 'utf8')] as const,
)

// @obligation UE-36 AC-30 MS-33
void test('UE-36: the MCP never runs a shell and keeps its own code apart from the guard MCP', () => {
  assert.ok(source.length >= 10)
  for (const [file, text] of source) {
    assert.doesNotMatch(text, /child_process|\bexec(Sync|File)?\(|\bspawn(Sync)?\(/u, file)
    assert.doesNotMatch(text, /internal\/mcp/u, file)
  }
})

/** The code without its comments: a comment may name the products that share the standard (AF-D166). */
const codeOnly = (text: string): string =>
  text.replaceAll(/\/\*[\s\S]*?\*\//gu, '').replaceAll(/^\s*\/\/.*$/gmu, '')

// @obligation UE-36 AC-30 MS-33 AC-45
void test('UE-36 AC-45: no code, tool listing or handshake text in the MCP says paqad', async () => {
  for (const [file, text] of source) assert.doesNotMatch(codeOnly(text), /paqad/iu, file)
  const frames = await session(
    toolDeps(project(false)),
    [call(1, 'initialize', { protocolVersion: '2025-06-18' }), call(2, 'tools/list')],
    500,
  )
  assert.equal(frames.length, 2)
  assert.doesNotMatch(JSON.stringify(frames), /paqad/iu)
})

// @obligation AC-46 MS-53
void test('AC-46 (MS-53): the retired revision error code appears in no source, standard data file or the standard doc', () => {
  const retired = ['protocol', 'revision', 'unsupported'].join('_')
  const standard = join(here, '../../contract/mcp-standard')
  const data = readdirSync(standard)
    .filter((name) => name.endsWith('.json'))
    .map((name) => join(standard, name))
  const doc = join(here, '../../../docs/design/mcp-tool-standard.md')
  const files = [...codeFiles('../src'), ...data, doc]
  assert.ok(data.length >= 3)
  for (const file of files) assert.ok(!readFileSync(file, 'utf8').includes(retired), file)
})

// @obligation UE-36 AC-30 MS-33
void test('UE-36: the package has no third-party dependency but the contract and keeps no copy of the standard', () => {
  const pack = JSON.parse(readFileSync(join(here, '../package.json'), 'utf8')) as {
    dependencies: Record<string, string>
    bin: Record<string, string>
    files: string[]
  }
  assert.deepEqual(Object.keys(pack.dependencies), ['@baori/contract', 'baori'])
  assert.equal(pack.bin['baori-mcp'], './bin/baori-mcp.js')
  assert.ok(!pack.files.some((file) => file.includes('standard')))
  assert.ok(pack.files.includes('src/docs/docs-key.pub'))
})

void test('EF-07 AC-8: a value from an agent is quoted so it cannot add a shell command', () => {
  assert.equal(quoted('production'), 'production')
  assert.equal(quoted('a; rm -rf ~'), `'a; rm -rf ~'`)
  assert.equal(quoted('$(touch x)'), `'$(touch x)'`)
  assert.equal(quoted(`it's`), `'it'\\''s'`)
  assert.equal(quoted(''), `''`)
})
