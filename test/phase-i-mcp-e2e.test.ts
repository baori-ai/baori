import assert from 'node:assert/strict'
import { spawn } from 'node:child_process'
import { mkdtempSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'

const bin = fileURLToPath(new URL('../packages/mcp/bin/baori-mcp.js', import.meta.url))

const request = (id: number, method: string, params?: unknown): string =>
  `${JSON.stringify({ jsonrpc: '2.0', id, method, ...(params === undefined ? {} : { params }) })}\n`

/** Runs the installed MCP binary on stdio over the lines and gives every frame it wrote. */
async function session(cwd: string, lines: readonly string[]): Promise<Record<string, unknown>[]> {
  const child = spawn(process.execPath, [bin], { cwd, stdio: ['pipe', 'pipe', 'pipe'] })
  let out = ''
  child.stdout.setEncoding('utf8').on('data', (chunk: string) => (out += chunk))
  child.stdin.end(lines.join(''))
  await new Promise((resolve) => child.once('close', resolve))
  return out
    .split('\n')
    .filter((line) => line !== '')
    .map((line) => JSON.parse(line) as Record<string, unknown>)
}

// @obligation AC-107
// @obligation AC-85
void test('AC-107 AC-85: the MCP binary over stdio lists the renamed tools and proposes a release without signing', async () => {
  const root = mkdtempSync(join(tmpdir(), 'baori-mcp-e2e-'))
  try {
    writeFileSync(join(root, 'baori.config.ts'), 'export default {}\n')
    const frames = await session(root, [
      request(1, 'initialize', { protocolVersion: '2025-06-18' }),
      request(2, 'tools/list'),
      request(3, 'tools/call', {
        name: 'release_propose',
        arguments: { environment: 'production' },
      }),
      request(4, 'tools/call', { name: 'release', arguments: {} }),
    ])
    const byId = new Map(frames.map((frame) => [frame.id, frame.result as Record<string, unknown>]))
    assert.equal(byId.get(1)?.protocolVersion, '2025-06-18')
    const names = ((byId.get(2)?.tools ?? []) as { name: string }[]).map((tool) => tool.name)
    assert.ok(names.includes('release_propose') && names.includes('run_log_list'), names.join(','))
    const proposal = byId.get(3)?.structuredContent as Record<string, unknown>
    assert.equal(proposal.command, 'baori release --env production')
    assert.doesNotMatch(JSON.stringify(proposal), /signature|envelope/u)
    const renamed = byId.get(4)?.structuredContent as Record<string, unknown>
    assert.equal(renamed.code, 'tool_renamed')
  } finally {
    rmSync(root, { recursive: true, force: true })
  }
})
