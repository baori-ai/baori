import assert from 'node:assert/strict'
import { readdirSync, readFileSync } from 'node:fs'
import { dirname, join } from 'node:path'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'

import { toolDefinitions } from '../src/schemas.js'
import { initialMessages } from './mcp-support.js'

const here = dirname(fileURLToPath(import.meta.url))
const files = (folder: string): string[] =>
  readdirSync(join(here, folder))
    .filter((name) => /\.(ts|js)$/u.test(name))
    .map((name) => join(here, folder, name))
const source = [...files('../src'), ...files('../bin')].map(
  (file) => [file, readFileSync(file, 'utf8')] as const,
)

// @obligation UE-36
// @obligation AC-50
void test('UE-36: the MCP never runs a shell and keeps its own code apart from the guard MCP', () => {
  assert.ok(source.length >= 5)
  for (const [file, text] of source) {
    assert.doesNotMatch(text, /child_process|\bexec(Sync|File)?\(|\bspawn(Sync)?\(/u, file)
    assert.doesNotMatch(text, /internal\/mcp/u, file)
  }
})

// @obligation UE-36
// @obligation AC-50
void test('UE-36: no name, description or message in the MCP says paqad', async () => {
  for (const [file, text] of source) assert.doesNotMatch(text, /paqad/iu, file)
  assert.doesNotMatch(JSON.stringify(toolDefinitions), /paqad/iu)
  assert.doesNotMatch(JSON.stringify(await initialMessages()), /paqad/iu)
})

// @obligation UE-36
void test('UE-36: the package says it is local only and has no third-party dependency', () => {
  const pack = JSON.parse(readFileSync(join(here, '../package.json'), 'utf8')) as {
    dependencies: Record<string, string>
    bin: Record<string, string>
  }
  assert.deepEqual(Object.keys(pack.dependencies), ['baori'])
  assert.equal(pack.bin['baori-mcp'], './bin/baori-mcp.js')
})
