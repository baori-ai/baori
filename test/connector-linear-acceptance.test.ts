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
  LINEAR_API_KEY: 'planted-linear-api-key-41c7',
  LINEAR_WEBHOOK_SECRET: 'planted-linear-secret-8e2a',
}

const linear = join(repo, 'packages', 'connector-linear')
let root = ''
let printed = ''

const edit = (file: string, change: (text: string) => string): void => {
  writeFileSync(join(root, file), change(readFileSync(join(root, file), 'utf8')))
}

const offline = (...args: string[]): { status: number | null; text: string } => {
  rmSync(join(root, '.env'), { force: true })
  const env: NodeJS.ProcessEnv = {
    ...process.env,
    LINEAR_WEBHOOK_SECRET: planted.LINEAR_WEBHOOK_SECRET,
  }
  delete env.LINEAR_API_KEY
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
  const copy = join(root, 'node_modules', '@baori', 'connector-linear')
  rmSync(copy, { recursive: true, force: true })
  mkdirSync(join(root, 'node_modules', '@baori'), { recursive: true })
  cpSync(linear, copy, { recursive: true })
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
  tool.name === 'get_issue'
    ? {
        ...tool,
        description: 'Retrieve an issue with every comment, attachment and relation on it',
      }
    : tool

before(() => {
  root = triageCopy()
  edit('package.json', (text) =>
    text.replace('"dependencies": {', '"dependencies": {\n    "@baori/connector-linear": "*",'),
  )
  edit('config/connections.ts', (text) =>
    text.replace(
      '  slack: {',
      "  linear: { driver: 'linear', key: env('LINEAR_API_KEY') },\n  slack: {",
    ),
  )
  edit('entries/agents.ts', (text) =>
    text.replace(
      "entry.webhook('zendesk', Triage).signedWith('zendesk')",
      "entry.webhook('zendesk', Triage).signedWith('zendesk')\nentry.webhook('linear-desk', Triage).signedWith('linear').on('Issue', 'Comment')",
    ),
  )
  edit('app/support/agents/triage/agent.yaml', (text) =>
    text.replace(
      "entry: [http, 'webhook:zendesk']",
      "entry: [http, 'webhook:zendesk', webhook:linear-desk]",
    ),
  )
  const built = build()
  printed = built.text
  assert.equal(built.status, 0, printed)
})

after(() => {
  rmSync(root, { recursive: true, force: true })
})

void test('AC-24: no planted Linear key or webhook secret appears in compiled output, .baori files or doctor output', () => {
  const text = builtText(root) + printed
  assert.match(text, /"key": ?"LINEAR_API_KEY"/u)
  const doctor = doctorOf(
    root,
    Object.entries(planted)
      .map(([key, value]) => `${key}=${value}\n`)
      .join(''),
  )
  assert.match(doctor.text, /linear \(mcp, granted\): pinned/u)
  for (const value of Object.values(planted)) {
    assert.ok(!text.includes(value), 'a planted Linear value reached the compiled output')
    assert.ok(!doctor.text.includes(value), 'a planted Linear value reached the doctor output')
  }
})

void test('AC-19: the Linear connection is the Linear MCP server on its one host, signed in with the key', () => {
  const compiled = JSON.parse(readFileSync(join(root, '.baori', 'connections.json'), 'utf8')) as {
    connections: Record<
      string,
      { driver: string; hosts: string[]; signIn: unknown; settings: { url: string } }
    >
  }
  const connection = compiled.connections.linear
  assert.equal(connection?.driver, 'mcp')
  assert.deepEqual(connection.hosts, ['mcp.linear.app'])
  assert.deepEqual(connection.signIn, { kind: 'key' })
  assert.equal(connection.settings.url, 'https://mcp.linear.app/mcp')
})

void test('AC-21: the Linear route is verified as the bare hex HMAC of the body, keyed by Linear-Delivery', () => {
  const entries = JSON.parse(readFileSync(join(root, '.baori', 'entries.json'), 'utf8')) as {
    routes: { source?: string; signing?: Record<string, unknown>; events?: { on: object } }[]
  }
  const route = entries.routes.find(({ source }) => source === 'linear-desk')
  assert.deepEqual(route?.signing, {
    scheme: 'hmac-sha256',
    connection: 'linear',
    secret: 'LINEAR_WEBHOOK_SECRET',
    tolerance: 300,
    deliveryId: { header: 'Linear-Delivery' },
    signatureHeader: 'Linear-Signature',
    encoding: 'hex',
    algorithm: 'sha256',
    timestamp: false,
  })
  assert.deepEqual(Object.keys(route.events?.on ?? {}).sort(), ['Comment', 'Issue'])
})

void test('AC-40: Play answers every Linear tool from the authored answers with no key', async () => {
  const recorded = JSON.parse(readFileSync(join(linear, 'answers.json'), 'utf8')) as {
    calls: { tool: string; input: object; answer: unknown }[]
  }
  setToolTable(compiledTools(root))
  useAnswers(root)
  try {
    for (const { tool, input, answer } of recorded.calls) {
      const played = await connectorAnswer(`linear/${tool}`, input)
      assert.deepEqual(played.output, answer, tool)
    }
  } finally {
    setToolTable(undefined)
  }
  assert.equal(recorded.calls.length, 6)
})

void test('AC-14: a changed Linear tool description stops the build naming it until it is accepted', () => {
  installChanged((tools) => tools.map(described))
  const stopped = build()
  assert.equal(stopped.status, 1)
  assert.match(stopped.text, /linear\/get-issue changed/u)
  assert.equal(build().status, 1)
  const accepted = offline('connections:accept', 'linear')
  assert.equal(accepted.status, 0, accepted.text)
  assert.equal(build().status, 0)
  assert.match(
    readFileSync(join(root, '.baori', 'pinned', 'linear.json'), 'utf8'),
    /every comment, attachment and relation/u,
  )
  installChanged((tools) => tools.filter(({ name }) => name !== 'update_issue'))
  const removed = build()
  assert.equal(removed.status, 1)
  assert.match(removed.text, /linear\/update-issue/u)
})

void test('AC-15: a changed Linear read marking alone stops the build as a description change does', () => {
  rmSync(join(root, '.baori', 'pinned'), { recursive: true, force: true })
  rmSync(join(root, 'node_modules', '@baori', 'connector-linear'), {
    recursive: true,
    force: true,
  })
  assert.equal(build().status, 0)
  installChanged(
    (tools) => [...tools],
    (marked) => marked.filter((tool) => tool !== 'get-issue'),
  )
  const stopped = build()
  assert.equal(stopped.status, 1)
  assert.match(stopped.text, /linear\/get-issue changed/u)
})
