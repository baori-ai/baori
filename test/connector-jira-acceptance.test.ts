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
  JIRA_API_KEY: 'planted-jira-api-key-6d1f',
  JIRA_WEBHOOK_SECRET: 'planted-jira-secret-3c8e',
}

const jira = join(repo, 'packages', 'connector-jira')
let root = ''
let printed = ''

const edit = (file: string, change: (text: string) => string): void => {
  writeFileSync(join(root, file), change(readFileSync(join(root, file), 'utf8')))
}

const offline = (...args: string[]): { status: number | null; text: string } => {
  rmSync(join(root, '.env'), { force: true })
  const env: NodeJS.ProcessEnv = {
    ...process.env,
    JIRA_WEBHOOK_SECRET: planted.JIRA_WEBHOOK_SECRET,
  }
  delete env.JIRA_API_KEY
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
  const copy = join(root, 'node_modules', '@baori', 'connector-jira')
  rmSync(copy, { recursive: true, force: true })
  mkdirSync(join(root, 'node_modules', '@baori'), { recursive: true })
  cpSync(jira, copy, { recursive: true })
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
  tool.name === 'getJiraIssue'
    ? { ...tool, description: 'Get a Jira work item and every comment and link on it.' }
    : tool

before(() => {
  root = triageCopy()
  edit('package.json', (text) =>
    text.replace('"dependencies": {', '"dependencies": {\n    "@baori/connector-jira": "*",'),
  )
  edit('config/connections.ts', (text) =>
    text.replace('  slack: {', "  jira: { driver: 'jira', key: env('JIRA_API_KEY') },\n  slack: {"),
  )
  edit('entries/agents.ts', (text) =>
    text.replace(
      "entry.webhook('zendesk', Triage).signedWith('zendesk')",
      "entry.webhook('zendesk', Triage).signedWith('zendesk')\nentry.webhook('jira-desk', Triage).signedWith('jira').on('jira:issue_created', 'comment_created')",
    ),
  )
  edit('app/support/agents/triage/agent.yaml', (text) =>
    text.replace(
      "entry: [http, 'webhook:zendesk']",
      "entry: [http, 'webhook:zendesk', webhook:jira-desk]",
    ),
  )
  const built = build()
  printed = built.text
  assert.equal(built.status, 0, printed)
})

after(() => {
  rmSync(root, { recursive: true, force: true })
})

void test('AC-24: no planted Jira key or webhook secret appears in compiled output, .baori files or doctor output', () => {
  const text = builtText(root) + printed
  assert.match(text, /"key": ?"JIRA_API_KEY"/u)
  const doctor = doctorOf(
    root,
    Object.entries(planted)
      .map(([key, value]) => `${key}=${value}\n`)
      .join(''),
  )
  assert.match(doctor.text, /jira \(mcp, granted\): pinned/u)
  for (const value of Object.values(planted)) {
    assert.ok(!text.includes(value), 'a planted Jira value reached the compiled output')
    assert.ok(!doctor.text.includes(value), 'a planted Jira value reached the doctor output')
  }
})

void test('AC-19: the Jira connection is the Atlassian MCP server on its one host, signed in with the key', () => {
  const compiled = JSON.parse(readFileSync(join(root, '.baori', 'connections.json'), 'utf8')) as {
    connections: Record<
      string,
      { driver: string; hosts: string[]; signIn: unknown; settings: { url: string } }
    >
  }
  const connection = compiled.connections.jira
  assert.equal(connection?.driver, 'mcp')
  assert.deepEqual(connection.hosts, ['mcp.atlassian.com'])
  assert.deepEqual(connection.signIn, { kind: 'key' })
  assert.equal(connection.settings.url, 'https://mcp.atlassian.com/v2/mcp')
})

void test('AC-21: the Jira route is verified as sha256= hex HMAC of the body, keyed by the identifier header', () => {
  const entries = JSON.parse(readFileSync(join(root, '.baori', 'entries.json'), 'utf8')) as {
    routes: { source?: string; signing?: Record<string, unknown>; events?: { on: object } }[]
  }
  const route = entries.routes.find(({ source }) => source === 'jira-desk')
  assert.deepEqual(route?.signing, {
    scheme: 'hmac-sha256',
    connection: 'jira',
    secret: 'JIRA_WEBHOOK_SECRET',
    tolerance: 300,
    deliveryId: { header: 'X-Atlassian-Webhook-Identifier' },
    signatureHeader: 'X-Hub-Signature',
    encoding: 'hex',
    algorithm: 'sha256',
    prefix: 'sha256=',
    timestamp: false,
  })
  assert.deepEqual(Object.keys(route.events?.on ?? {}).sort(), [
    'comment_created',
    'jira:issue_created',
  ])
})

void test('AC-40: Play answers every Jira tool from the authored answers with no key', async () => {
  const recorded = JSON.parse(readFileSync(join(jira, 'answers.json'), 'utf8')) as {
    calls: { tool: string; input: object; answer: unknown }[]
  }
  setToolTable(compiledTools(root))
  useAnswers(root)
  try {
    for (const { tool, input, answer } of recorded.calls) {
      const played = await connectorAnswer(`jira/${tool}`, input)
      assert.deepEqual(played.output, answer, tool)
    }
  } finally {
    setToolTable(undefined)
  }
  assert.equal(recorded.calls.length, 5)
})

void test('AC-14: a changed Jira tool description stops the build naming it until it is accepted', () => {
  installChanged((tools) => tools.map(described))
  const stopped = build()
  assert.equal(stopped.status, 1)
  assert.match(stopped.text, /jira\/get-jira-issue changed/u)
  assert.equal(build().status, 1)
  const accepted = offline('connections:accept', 'jira')
  assert.equal(accepted.status, 0, accepted.text)
  assert.equal(build().status, 0)
  assert.match(
    readFileSync(join(root, '.baori', 'pinned', 'jira.json'), 'utf8'),
    /every comment and link/u,
  )
  installChanged((tools) => tools.filter(({ name }) => name !== 'transitionJiraIssue'))
  const removed = build()
  assert.equal(removed.status, 1)
  assert.match(removed.text, /jira\/transition-jira-issue/u)
})

void test('AC-15: a changed Jira read marking alone stops the build as a description change does', () => {
  rmSync(join(root, '.baori', 'pinned'), { recursive: true, force: true })
  rmSync(join(root, 'node_modules', '@baori', 'connector-jira'), {
    recursive: true,
    force: true,
  })
  assert.equal(build().status, 0)
  installChanged(
    (tools) => [...tools],
    (marked) => marked.filter((tool) => tool !== 'get-jira-issue'),
  )
  const stopped = build()
  assert.equal(stopped.status, 1)
  assert.match(stopped.text, /jira\/get-jira-issue changed/u)
})
