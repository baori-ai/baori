import assert from 'node:assert/strict'
import { spawnSync } from 'node:child_process'
import { cpSync, mkdirSync, readFileSync, rmSync, writeFileSync } from 'node:fs'
import { join } from 'node:path'
import { after, before, test } from 'node:test'

import { connectorAnswer, useAnswers } from '../packages/baori/src/connectors/fakes/answer.js'
import { setToolTable } from '../packages/baori/src/connectors/tool-table.js'
import { compiledTools } from '../packages/baori/src/connectors/tools-file.js'
import { bin, repo, triageCopy } from './cli-harness.js'
import { builtText, doctorOf } from './connectors/zendesk-shop.js'

const planted = {
  INTERCOM_ACCESS_TOKEN: 'planted-intercom-token-2b7c',
  INTERCOM_CLIENT_SECRET: 'planted-intercom-secret-9e4a',
}

const intercom = join(repo, 'packages', 'connector-intercom')
let root = ''
let printed = ''

const edit = (file: string, change: (text: string) => string): void => {
  writeFileSync(join(root, file), change(readFileSync(join(root, file), 'utf8')))
}

const offline = (...args: string[]): { status: number | null; text: string } => {
  rmSync(join(root, '.env'), { force: true })
  const env: NodeJS.ProcessEnv = {
    ...process.env,
    INTERCOM_CLIENT_SECRET: planted.INTERCOM_CLIENT_SECRET,
  }
  delete env.INTERCOM_ACCESS_TOKEN
  const run = spawnSync(process.execPath, [bin, ...args], { cwd: root, encoding: 'utf8', env })
  return { status: run.status, text: run.stdout + run.stderr }
}

const build = (): { status: number | null; text: string } => offline('build')

interface PinnedTool {
  readonly name: string
  readonly description: string
}

const installChanged = (
  tools: (pinned: readonly PinnedTool[]) => PinnedTool[],
  read: (marked: readonly string[]) => string[] = (marked) => [...marked],
): void => {
  const copy = join(root, 'node_modules', '@baori', 'connector-intercom')
  rmSync(copy, { recursive: true, force: true })
  mkdirSync(join(root, 'node_modules', '@baori'), { recursive: true })
  cpSync(intercom, copy, { recursive: true })
  const pin = JSON.parse(readFileSync(join(copy, 'pinned.json'), 'utf8')) as {
    tools: PinnedTool[]
  }
  const manifest = JSON.parse(readFileSync(join(copy, 'package.json'), 'utf8')) as {
    baori: { mcp: { read: string[] } }
  }
  const mcp = { ...manifest.baori.mcp, read: read(manifest.baori.mcp.read) }
  const changed = { ...manifest, baori: { ...manifest.baori, mcp } }
  writeFileSync(join(copy, 'pinned.json'), JSON.stringify({ ...pin, tools: tools(pin.tools) }))
  writeFileSync(join(copy, 'package.json'), JSON.stringify(changed))
}

const described = (tool: PinnedTool): PinnedTool =>
  tool.name === 'get_contact'
    ? { ...tool, description: 'Get a contact and every company it belongs to.' }
    : tool

before(() => {
  root = triageCopy()
  edit('package.json', (text) =>
    text.replace('"dependencies": {', '"dependencies": {\n    "@baori/connector-intercom": "*",'),
  )
  edit('config/connections.ts', (text) =>
    text.replace(
      '  slack: {',
      "  intercom: { driver: 'intercom', key: env('INTERCOM_ACCESS_TOKEN') },\n  slack: {",
    ),
  )
  edit('entries/agents.ts', (text) =>
    text.replace(
      "entry.webhook('zendesk', Triage).signedWith('zendesk')",
      "entry.webhook('zendesk', Triage).signedWith('zendesk')\nentry.webhook('intercom-desk', Triage).signedWith('intercom').on('conversation.user.created')",
    ),
  )
  edit('app/support/agents/triage/agent.yaml', (text) =>
    text.replace(
      "entry: [http, 'webhook:zendesk']",
      "entry: [http, 'webhook:zendesk', webhook:intercom-desk]",
    ),
  )
  const built = build()
  printed = built.text
  assert.equal(built.status, 0, printed)
})

after(() => {
  rmSync(root, { recursive: true, force: true })
})

void test('AC-24: no planted Intercom token or client secret appears in compiled output, .baori files or doctor output', () => {
  const text = builtText(root) + printed
  assert.match(text, /"key": ?"INTERCOM_ACCESS_TOKEN"/u)
  const doctor = doctorOf(
    root,
    Object.entries(planted)
      .map(([key, value]) => `${key}=${value}\n`)
      .join(''),
  )
  assert.match(doctor.text, /intercom \(mcp, granted\): pinned/u)
  for (const value of Object.values(planted)) {
    assert.ok(!text.includes(value), 'a planted Intercom value reached the compiled output')
    assert.ok(!doctor.text.includes(value), 'a planted Intercom value reached the doctor output')
  }
})

void test('AC-19: the connection is the MCP server on its one host, signed in with the bearer key', () => {
  const compiled = JSON.parse(readFileSync(join(root, '.baori', 'connections.json'), 'utf8')) as {
    connections: Record<
      string,
      { driver: string; hosts: string[]; signIn: unknown; settings: { url: string } }
    >
  }
  const connection = compiled.connections.intercom
  assert.equal(connection?.driver, 'mcp')
  assert.deepEqual(connection.hosts, ['mcp.intercom.com'])
  assert.deepEqual(connection.signIn, { kind: 'key' })
  assert.equal(connection.settings.url, 'https://mcp.intercom.com/mcp')
})

void test('AC-21: the Intercom route is verified as sha1= hex HMAC-SHA1 of the body with no timestamp', () => {
  const entries = JSON.parse(readFileSync(join(root, '.baori', 'entries.json'), 'utf8')) as {
    routes: { source?: string; signing?: Record<string, unknown> }[]
  }
  const route = entries.routes.find(({ source }) => source === 'intercom-desk')
  assert.deepEqual(route?.signing, {
    scheme: 'hmac-sha256',
    connection: 'intercom',
    secret: 'INTERCOM_CLIENT_SECRET',
    tolerance: 300,
    deliveryId: { field: 'id' },
    signatureHeader: 'X-Hub-Signature',
    encoding: 'hex',
    algorithm: 'sha1',
    prefix: 'sha1=',
    timestamp: false,
  })
})

void test('AC-40: Play answers every Intercom tool from the recorded answers with no key', async () => {
  const recorded = JSON.parse(readFileSync(join(intercom, 'answers.json'), 'utf8')) as {
    calls: { tool: string; input: object; answer: unknown }[]
  }
  setToolTable(compiledTools(root))
  useAnswers(root)
  try {
    for (const { tool, input, answer } of recorded.calls) {
      const played = await connectorAnswer(`intercom/${tool}`, input)
      assert.deepEqual(played.output, answer, tool)
    }
  } finally {
    setToolTable(undefined)
  }
  assert.equal(recorded.calls.length, 4)
})

void test('AC-14: a changed or removed Intercom tool stops the build naming it, and after accepting it builds', () => {
  installChanged((tools) => tools.map(described))
  const stopped = build()
  assert.equal(stopped.status, 1)
  assert.match(stopped.text, /intercom\/get-contact changed/u)
  const accepted = offline('connections:accept', 'intercom')
  assert.equal(accepted.status, 0, accepted.text)
  assert.equal(build().status, 0)
  assert.match(
    readFileSync(join(root, '.baori', 'pinned', 'intercom.json'), 'utf8'),
    /every company/u,
  )
  installChanged((tools) => tools.filter(({ name }) => name !== 'get_conversation'))
  const removed = build()
  assert.equal(removed.status, 1)
  assert.match(removed.text, /intercom\/get-conversation/u)
})

void test('AC-15: a changed read marking alone stops the build as a description change does', () => {
  rmSync(join(root, '.baori', 'pinned'), { recursive: true, force: true })
  rmSync(join(root, 'node_modules', '@baori', 'connector-intercom'), {
    recursive: true,
    force: true,
  })
  assert.equal(build().status, 0)
  installChanged(
    (tools) => [...tools],
    (marked) => marked.filter((tool) => tool !== 'get-contact'),
  )
  const stopped = build()
  assert.equal(stopped.status, 1)
  assert.match(stopped.text, /intercom\/get-contact changed/u)
})
