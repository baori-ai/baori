import assert from 'node:assert/strict'
import { existsSync, readFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

import { main } from '../src/cli/main.js'
import { connectorFindings } from '../src/connector/index.js'
import { keep } from './cli-support.js'
import { within } from './config-support.js'

void test('AC-2: make:connector --mcp scaffolds a package backed by the server, with an empty pin and answers, that passes', () =>
  within({}, async (root) => {
    const io = keep(root)
    const args = ['make:connector', 'tracker', '--mcp', 'https://mcp.tracker.example/mcp']
    assert.equal(await main(args, io), 0)
    const folder = join(root, 'connector-tracker')
    const manifest = JSON.parse(readFileSync(join(folder, 'package.json'), 'utf8')) as {
      baori: { hosts: string[]; mcp: { url: string }; description?: string }
    }
    assert.deepEqual(manifest.baori.hosts, ['mcp.tracker.example'])
    assert.equal(manifest.baori.mcp.url, 'https://mcp.tracker.example/mcp')
    assert.equal(manifest.baori.description, undefined)
    assert.equal(existsSync(join(folder, 'fake.js')), false)
    assert.ok(existsSync(join(folder, 'pinned.json')))
    assert.deepEqual(await connectorFindings(folder), [])
    assert.match(io.lines[0] ?? '', /the MCP server https:\/\/mcp\.tracker\.example\/mcp/u)
  }))

void test('AC-2: --mcp with an http address off loopback, or with --from, is refused', () =>
  within({}, async (root) => {
    for (const args of [
      ['tracker', '--mcp', 'http://mcp.tracker.example/mcp'],
      ['tracker', '--mcp', 'https://mcp.tracker.example/mcp', '--from', 'api.json'],
    ]) {
      const io = keep(root)
      assert.equal(await main(['make:connector', ...args], io), 1)
      assert.equal(existsSync(join(root, 'connector-tracker')), false)
    }
  }))
