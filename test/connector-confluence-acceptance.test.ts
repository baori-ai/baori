import assert from 'node:assert/strict'
import { spawnSync } from 'node:child_process'
import { cpSync, mkdirSync, readFileSync, rmSync, writeFileSync } from 'node:fs'
import { join } from 'node:path'
import { after, before, test } from 'node:test'

import { connectorAnswer, useAnswers } from '../packages/baori/src/connectors/fakes/answer.js'
import { setToolTable } from '../packages/baori/src/connectors/tool-table.js'
import { compiledTools } from '../packages/baori/src/connectors/tools-file.js'
import { bin, repo, shopCopy } from './cli-harness.js'
import { builtText, doctorOf } from './connectors/zendesk-shop.js'

const plantedKey = 'planted-confluence-api-key-9b2e'
const confluence = join(repo, 'packages', 'connector-confluence')
let root = ''
let printed = ''

interface PinnedTool {
  readonly name: string
  readonly description: string
}

interface Manifest {
  readonly baori: { readonly mcp: { readonly read: string[] } }
}

const rewrite = (file: string, change: (text: string) => string): void => {
  writeFileSync(file, change(readFileSync(file, 'utf8')))
}

const run = (...args: string[]): { status: number | null; text: string } => {
  rmSync(join(root, '.env'), { force: true })
  const env: NodeJS.ProcessEnv = { ...process.env }
  delete env.CONFLUENCE_API_KEY
  const done = spawnSync(process.execPath, [bin, ...args], { cwd: root, encoding: 'utf8', env })
  return { status: done.status, text: done.stdout + done.stderr }
}

const installed = (): string => join(root, 'node_modules', '@baori', 'connector-confluence')

const installCopy = (
  tools: (pinned: readonly PinnedTool[]) => PinnedTool[],
  read: (marked: readonly string[]) => string[],
): void => {
  rmSync(installed(), { recursive: true, force: true })
  mkdirSync(join(root, 'node_modules', '@baori'), { recursive: true })
  cpSync(confluence, installed(), { recursive: true })
  rewrite(join(installed(), 'pinned.json'), (text) => {
    const pin = JSON.parse(text) as { tools: PinnedTool[] }
    return JSON.stringify({ ...pin, tools: tools(pin.tools) })
  })
  rewrite(join(installed(), 'package.json'), (text) => {
    const manifest = JSON.parse(text) as Manifest
    const mcp = { ...manifest.baori.mcp, read: read(manifest.baori.mcp.read) }
    return JSON.stringify({ ...manifest, baori: { ...manifest.baori, mcp } })
  })
}

before(() => {
  root = shopCopy()
  rewrite(join(root, 'package.json'), (text) =>
    text.replace('"dependencies": {', '"dependencies": {\n    "@baori/connector-confluence": "*",'),
  )
  rewrite(join(root, 'config', 'connections.ts'), (text) =>
    text.replace(
      '  slack: {',
      "  confluence: { driver: 'confluence', key: env('CONFLUENCE_API_KEY') },\n  slack: {",
    ),
  )
  const built = run('build')
  printed = built.text
  assert.equal(built.status, 0, printed)
})

after(() => {
  rmSync(root, { recursive: true, force: true })
})

void test('AC-24: no planted Confluence key appears in compiled output, .baori files or doctor output', () => {
  const text = builtText(root) + printed
  assert.match(text, /"key": ?"CONFLUENCE_API_KEY"/u)
  const doctor = doctorOf(root, `CONFLUENCE_API_KEY=${plantedKey}\n`)
  assert.match(doctor.text, /confluence \(mcp, not granted\): pinned/u)
  assert.ok(!text.includes(plantedKey), 'the planted Confluence key reached the compiled output')
  assert.ok(
    !doctor.text.includes(plantedKey),
    'the planted Confluence key reached the doctor output',
  )
})

void test('AC-19: the Confluence connection is the Atlassian MCP server on its one host, with no webhook', () => {
  const compiled = JSON.parse(readFileSync(join(root, '.baori', 'connections.json'), 'utf8')) as {
    connections: Record<
      string,
      { driver: string; hosts: string[]; signIn: unknown; settings: { url: string } }
    >
  }
  const { driver, hosts, signIn, settings } = compiled.connections.confluence ?? {}
  assert.equal(driver, 'mcp')
  assert.deepEqual(hosts, ['mcp.atlassian.com'])
  assert.deepEqual(signIn, { kind: 'key' })
  assert.equal(settings?.url, 'https://mcp.atlassian.com/v2/mcp')
  const entries = readFileSync(join(root, '.baori', 'entries.json'), 'utf8')
  assert.doesNotMatch(entries, /"connection": ?"confluence"/u)
})

void test('AC-40: Play answers every Confluence tool from the authored answers with no key', async () => {
  const authored = JSON.parse(readFileSync(join(confluence, 'answers.json'), 'utf8')) as {
    calls: { tool: string; input: object; answer: unknown }[]
  }
  assert.equal(authored.calls.length, 4)
  setToolTable(compiledTools(root))
  useAnswers(root)
  try {
    for (const call of authored.calls) {
      const played = await connectorAnswer(`confluence/${call.tool}`, call.input)
      assert.deepEqual(played.output, call.answer, call.tool)
    }
  } finally {
    setToolTable(undefined)
  }
})

void test('AC-14: a changed Confluence tool description stops the build naming it until it is accepted', () => {
  const wider = 'Read any Confluence content, with every comment and attachment on it.'
  installCopy(
    (tools) =>
      tools.map((tool) =>
        tool.name === 'getConfluenceContent' ? { ...tool, description: wider } : tool,
      ),
    (marked) => [...marked],
  )
  const stopped = run('build')
  assert.equal(stopped.status, 1)
  assert.match(stopped.text, /confluence\/get-confluence-content changed/u)
  assert.equal(run('build').status, 1)
  const accepted = run('connections:accept', 'confluence')
  assert.equal(accepted.status, 0, accepted.text)
  assert.equal(run('build').status, 0)
  const kept = readFileSync(join(root, '.baori', 'pinned', 'confluence.json'), 'utf8')
  assert.match(kept, /every comment and attachment/u)
  installCopy(
    (tools) => tools.filter(({ name }) => name !== 'updateConfluenceContent'),
    (marked) => [...marked],
  )
  const removed = run('build')
  assert.equal(removed.status, 1)
  assert.match(removed.text, /confluence\/update-confluence-content/u)
})

void test('AC-15: a changed Confluence read marking alone stops the build as a description change does', () => {
  rmSync(join(root, '.baori', 'pinned'), { recursive: true, force: true })
  rmSync(installed(), { recursive: true, force: true })
  assert.equal(run('build').status, 0)
  installCopy(
    (tools) => [...tools],
    (marked) => marked.filter((tool) => tool !== 'search-confluence'),
  )
  const stopped = run('build')
  assert.equal(stopped.status, 1)
  assert.match(stopped.text, /confluence\/search-confluence changed/u)
})
