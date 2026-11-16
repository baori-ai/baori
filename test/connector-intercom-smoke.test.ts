import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

import { toolHash } from '../packages/baori/src/connectors/tool-hash.js'
import { repo } from './cli-harness.js'

type Env = Readonly<Record<string, string | undefined>>

const server = 'https://mcp.intercom.com/mcp'
const needs = ['INTERCOM_SMOKE_TOKEN', 'INTERCOM_SMOKE_CONVERSATION']

export function intercomSmokeOff(env: Env): string | undefined {
  const missing = needs.filter((name) => (env[name] ?? '') === '')
  if (missing.length === needs.length) return `the Intercom smoke is off: set ${needs.join(', ')}`
  return missing.length > 0
    ? `the Intercom smoke did not run: set ${missing.join(', ')}`
    : undefined
}

void test('AC-44: the Intercom smoke skips with no INTERCOM_SMOKE_ env, and says what to set', (t) => {
  assert.match(intercomSmokeOff({}) ?? '', /is off: set INTERCOM_SMOKE_TOKEN, /u)
  assert.match(
    intercomSmokeOff({ INTERCOM_SMOKE_TOKEN: 'x' }) ?? '',
    /did not run: set INTERCOM_SMOKE_CONVERSATION/u,
  )
  assert.equal(
    intercomSmokeOff({ INTERCOM_SMOKE_TOKEN: 'x', INTERCOM_SMOKE_CONVERSATION: '1' }),
    undefined,
  )
  const reason = intercomSmokeOff(process.env)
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

void test('AC-44: with a token, the pinned tools match the live list and a conversation reads', async (t) => {
  if (intercomSmokeOff(process.env) !== undefined) {
    t.skip('INTERCOM_SMOKE_TOKEN and INTERCOM_SMOKE_CONVERSATION are not set')
    return
  }
  const token = process.env.INTERCOM_SMOKE_TOKEN ?? ''
  const params = {
    protocolVersion: '2025-06-18',
    capabilities: {},
    clientInfo: { name: 'baori-smoke', version: '1' },
  }
  const opened = await rpc(token, '', { id: 1, method: 'initialize', params })
  await rpc(token, opened.session, { method: 'notifications/initialized' })
  const listed = await rpc(token, opened.session, { id: 2, method: 'tools/list' })
  const tools = (listed.result as { tools: Listed[] }).tools
  const pin = JSON.parse(
    readFileSync(join(repo, 'packages/connector-intercom/pinned.json'), 'utf8'),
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
      name,
    )
  }
  const id = process.env.INTERCOM_SMOKE_CONVERSATION ?? ''
  const read = await rpc(token, opened.session, {
    id: 3,
    method: 'tools/call',
    params: { name: 'get_conversation', arguments: { id } },
  })
  assert.equal((read.result as { isError?: boolean }).isError ?? false, false)
})
