import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

import { toolHash } from '../packages/baori/src/connectors/tool-hash.js'
import { repo } from './cli-harness.js'

type Env = Readonly<Record<string, string | undefined>>

const server = 'https://mcp.linear.app/mcp'
const needs = ['LINEAR_SMOKE_TOKEN', 'LINEAR_SMOKE_ISSUE']

export function linearSmokeOff(env: Env): string | undefined {
  const missing = needs.filter((name) => (env[name] ?? '') === '')
  if (missing.length === needs.length) return `the Linear smoke is off: set ${needs.join(', ')}`
  return missing.length > 0 ? `the Linear smoke did not run: set ${missing.join(', ')}` : undefined
}

void test('AC-44: the Linear smoke skips with no LINEAR_SMOKE_ env, and says what to set', (t) => {
  assert.match(linearSmokeOff({}) ?? '', /is off: set LINEAR_SMOKE_TOKEN, LINEAR_SMOKE_ISSUE/u)
  assert.match(
    linearSmokeOff({ LINEAR_SMOKE_TOKEN: 'x' }) ?? '',
    /did not run: set LINEAR_SMOKE_ISSUE$/u,
  )
  assert.equal(linearSmokeOff({ LINEAR_SMOKE_TOKEN: 'x', LINEAR_SMOKE_ISSUE: 'ENG-1' }), undefined)
  const reason = linearSmokeOff(process.env)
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

if (linearSmokeOff(process.env) === undefined)
  void test('AC-44: with a key, the pinned Linear tools match the live list and an issue reads', async () => {
    const token = process.env.LINEAR_SMOKE_TOKEN ?? ''
    const params = {
      protocolVersion: '2025-06-18',
      capabilities: {},
      clientInfo: { name: 'baori-smoke', version: '1' },
    }
    const opened = await rpc(token, '', { id: 1, method: 'initialize', params })
    await rpc(token, opened.session, { method: 'notifications/initialized' })
    const tools = await listAll(token, opened.session)
    const pin = JSON.parse(
      readFileSync(join(repo, 'packages/connector-linear/pinned.json'), 'utf8'),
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
        `${name}: the pin was authored; accept the server's own text with connections:accept linear`,
      )
    }
    const id = process.env.LINEAR_SMOKE_ISSUE ?? ''
    const read = await rpc(token, opened.session, {
      id: 99,
      method: 'tools/call',
      params: { name: 'get_issue', arguments: { id } },
    })
    assert.equal((read.result as { isError?: boolean }).isError ?? false, false)
  })
