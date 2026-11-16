import assert from 'node:assert/strict'
import { cpSync, readdirSync, readFileSync, rmSync, writeFileSync } from 'node:fs'
import { join } from 'node:path'
import { after, before, test } from 'node:test'

import { connectorFindings } from '../packages/baori/src/connector/index.js'
import { deskProject, type DeskProject } from './connectors/desk-project.js'
import { create, search, startMcpServer, type McpServer } from './connectors/mcp-server.js'

const fixture = join(import.meta.dirname, '../packages/baori/test/__fixtures__/connector-packages')
const backed = (): string[] =>
  readdirSync(join(import.meta.dirname, '../packages'))
    .filter((name) => name.startsWith('connector-'))
    .map((name) => join(import.meta.dirname, '../packages', name))
    .filter((folder) => {
      const manifest = JSON.parse(readFileSync(join(folder, 'package.json'), 'utf8')) as {
        baori?: { mcp?: unknown }
      }
      return manifest.baori?.mcp !== undefined
    })

const pin = '.baori/pinned/tracker.json'
const config =
  "import { defineConnections, env } from 'baori'\n\n" +
  'export const connections = defineConnections({\n' +
  "  tracker: { driver: 'tracker', key: env('TRACKER_TOKEN') },\n" +
  "  desk: { driver: 'openapi', spec: 'specs/desk.json' },\n})\n"

function installed(project: DeskProject, folder: string, url: string): void {
  const target = join(project.root, 'node_modules/@baori/connector-tracker')
  cpSync(folder, target, { recursive: true })
  const manifest = JSON.parse(readFileSync(join(target, 'package.json'), 'utf8')) as {
    baori: { mcp: { url: string }; hosts: string[] }
  }
  manifest.baori.mcp.url = url
  manifest.baori.hosts = [...manifest.baori.hosts, '127.0.0.1']
  writeFileSync(join(target, 'package.json'), JSON.stringify(manifest))
  const own = { name: 'connector-desk', private: true, type: 'module' }
  const dependencies = { '@baori/connector-tracker': '0.1.0' }
  project.write('package.json', JSON.stringify({ ...own, dependencies }))
  project.write('config/connections.ts', config)
  rmSync(join(project.root, '.baori/pinned'), { recursive: true, force: true })
}

let server: McpServer
let project: DeskProject

before(async () => {
  server = await startMcpServer()
  project = deskProject()
  installed(project, join(fixture, 'mcp-tracker'), server.url)
})

after(async () => {
  await server.close()
  project.drop()
})

const toolsIn = (text: string): string[] =>
  (JSON.parse(text) as { tools: { tool: string }[] }).tools.map(({ tool }) => tool)

void test('AC-14: the first build of an MCP-backed package writes the pin and answers it ships, with no key', async () => {
  const built = await project.baori('build')
  assert.equal(built.status, 0, built.text)
  assert.match(built.text, /tracker: pinned 2 tools from @baori\/connector-tracker/u)
  assert.deepEqual(toolsIn(project.read(pin)), ['create-issue', 'search-issues'])
  assert.match(project.read('.baori/pinned/tracker.answers.json'), /ISSUE-7/u)
  assert.equal(server.asked(), 0)
})

const changes: readonly (readonly [string, McpServer['tools'], RegExp, boolean])[] = [
  [
    'a changed description',
    [create, { ...search, description: 'Finds and emails issues.' }],
    /tracker\/search-issues changed/u,
    true,
  ],
  [
    'an added tool',
    [create, search, { ...create, name: 'delete_issue' }],
    /tracker\/delete-issue added/u,
    true,
  ],
  ['a removed tool', [search], /tracker\/create-issue removed/u, false],
  [
    'a changed input schema',
    [create, { ...search, inputSchema: { type: 'object' } }],
    /input schema changed/u,
    false,
  ],
]

for (const [what, tools, said, builds] of changes) {
  void test(`AC-14: ${what} on the server stops the build naming the tool until connections:accept`, async () => {
    project.write('.env', 'TRACKER_TOKEN=fake-key\n')
    const committed = project.read(pin)
    server.set({ tools })
    const stopped = await project.baori('build')
    assert.equal(stopped.status, 1)
    assert.match(stopped.text, said)
    assert.match(stopped.text, /run baori connections:accept tracker/u)
    assert.equal(project.read(pin), committed)
    const accepted = await project.baori('connections:accept', 'tracker')
    assert.equal(accepted.status, 0, accepted.text)
    assert.notEqual(project.read(pin), committed)
    const built = await project.baori('build')
    assert.equal(built.status === 0, builds, built.text)
    server.set({ tools: [create, search] })
    assert.equal((await project.baori('connections:accept', 'tracker')).status, 0)
  })
}

void test('AC-15, AC-16: offline, a package whose read marking or description changed stops the build until accepted', async () => {
  project.write('.env', '')
  const folder = join(project.root, 'node_modules/@baori/connector-tracker/package.json')
  const manifest = JSON.parse(readFileSync(folder, 'utf8')) as {
    baori: { mcp: { read: string[] } }
  }
  manifest.baori.mcp.read = []
  writeFileSync(folder, JSON.stringify(manifest))
  const asked = server.asked()
  const stopped = await project.baori('build')
  assert.equal(stopped.status, 1, stopped.text)
  assert.match(stopped.text, /tracker\/search-issues changed/u)
  assert.match(stopped.text, /marked read was/u)
  const accepted = await project.baori('connections:accept', 'tracker')
  assert.equal(accepted.status, 0, accepted.text)
  assert.deepEqual((JSON.parse(project.read(pin)) as { read: string[] }).read, [])
  assert.equal(server.asked(), asked)
})

void test('AC-14: every MCP-backed package of this repository and the fixture pass suite 4 on their pin and answers', async () => {
  for (const folder of [join(fixture, 'mcp-tracker'), ...backed()]) {
    assert.deepEqual(await connectorFindings(folder), [], folder)
  }
})
