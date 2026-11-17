import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

import { toolHash } from '../packages/baori/src/connectors/tool-hash.js'
import { repo } from './cli-harness.js'

type Env = Readonly<Record<string, string | undefined>>

const server = 'https://mcp.atlassian.com/v2/mcp'
const needs = ['CONFLUENCE_SMOKE_TOKEN', 'CONFLUENCE_SMOKE_CLOUD_ID', 'CONFLUENCE_SMOKE_PAGE']

export function confluenceSmokeOff(env: Env): string | undefined {
  const missing = needs.filter((name) => (env[name] ?? '') === '')
  if (missing.length === needs.length) return `the Confluence smoke is off: set ${needs.join(', ')}`
  return missing.length > 0
    ? `the Confluence smoke did not run: set ${missing.join(', ')}`
    : undefined
}

void test('AC-44: the Confluence smoke skips with no CONFLUENCE_SMOKE_ env, and says what to set', (t) => {
  assert.match(
    confluenceSmokeOff({}) ?? '',
    /is off: set CONFLUENCE_SMOKE_TOKEN, CONFLUENCE_SMOKE_CLOUD_ID, /u,
  )
  assert.match(
    confluenceSmokeOff({ CONFLUENCE_SMOKE_TOKEN: 'x' }) ?? '',
    /did not run: set CONFLUENCE_SMOKE_CLOUD_ID, CONFLUENCE_SMOKE_PAGE/u,
  )
  const all = {
    CONFLUENCE_SMOKE_TOKEN: 'x',
    CONFLUENCE_SMOKE_CLOUD_ID: 'c',
    CONFLUENCE_SMOKE_PAGE: '1',
  }
  assert.equal(confluenceSmokeOff(all), undefined)
  const reason = confluenceSmokeOff(process.env)
  if (reason !== undefined) t.diagnostic(reason)
})

interface Listed {
  readonly name: string
  readonly description: string
  readonly inputSchema: object
  readonly outputSchema?: object
}

async function rpc(
  token: string,
  session: string,
  body: object,
): Promise<{ session: string; result: unknown }> {
  const answer = await fetch(server, {
    method: 'POST',
    headers: {
      authorization: `Bearer ${token}`,
      'content-type': 'application/json',
      accept: 'application/json, text/event-stream',
      ...(session === '' ? {} : { 'mcp-session-id': session }),
    },
    body: JSON.stringify({ jsonrpc: '2.0', ...body }),
  })
  const text = await answer.text()
  const json =
    text
      .split('\n')
      .find((line) => line.startsWith('data:'))
      ?.slice(5) ?? text
  const result = json.trim() === '' ? undefined : (JSON.parse(json) as { result?: unknown }).result
  return { session: answer.headers.get('mcp-session-id') ?? session, result }
}

async function listAll(token: string, session: string): Promise<Listed[]> {
  const tools: Listed[] = []
  let cursor: string | undefined
  for (let page = 2; page < 50; page++) {
    const params = cursor === undefined ? {} : { cursor }
    const listed = await rpc(token, session, { id: page, method: 'tools/list', params })
    const result = listed.result as { tools: Listed[]; nextCursor?: string }
    tools.push(...result.tools)
    cursor = result.nextCursor
    if (cursor === undefined || cursor === '') break
  }
  return tools
}

if (confluenceSmokeOff(process.env) === undefined)
  void test('AC-44: with a key, the pinned Confluence tools match the live list and a page reads', async () => {
    const token = process.env.CONFLUENCE_SMOKE_TOKEN ?? ''
    const params = {
      protocolVersion: '2025-06-18',
      capabilities: {},
      clientInfo: { name: 'baori-smoke', version: '1' },
    }
    const opened = await rpc(token, '', { id: 1, method: 'initialize', params })
    await rpc(token, opened.session, { method: 'notifications/initialized' })
    const tools = await listAll(token, opened.session)
    const pin = JSON.parse(
      readFileSync(join(repo, 'packages/connector-confluence/pinned.json'), 'utf8'),
    ) as {
      tools: { name: string; hash: string }[]
    }
    for (const { name, hash } of pin.tools) {
      const live = tools.find((tool) => tool.name === name)
      assert.ok(live !== undefined, name)
      const { description, inputSchema: input, outputSchema: output } = live
      assert.equal(
        toolHash({ name, description, input, ...(output === undefined ? {} : { output }) }),
        hash,
        `${name}: the pin was authored; accept the server's own text with connections:accept confluence`,
      )
    }
    const cloudId = process.env.CONFLUENCE_SMOKE_CLOUD_ID ?? ''
    const contentId = process.env.CONFLUENCE_SMOKE_PAGE ?? ''
    const read = await rpc(token, opened.session, {
      id: 99,
      method: 'tools/call',
      params: { name: 'getConfluenceContent', arguments: { cloudId, contentId } },
    })
    assert.equal((read.result as { isError?: boolean }).isError ?? false, false)
  })
