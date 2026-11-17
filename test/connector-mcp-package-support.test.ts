import assert from 'node:assert/strict'
import { mkdtempSync, readFileSync, rmSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { after, before, test } from 'node:test'

import { deskProject, type DeskProject } from './connectors/desk-project.js'
import { startMcpServer, type McpServer } from './connectors/mcp-server.js'

let server: McpServer
let project: DeskProject
let scratch = ''
let folder = ''

before(async () => {
  server = await startMcpServer()
  project = deskProject(server.url)
  project.write('.env', 'TRACKER_TOKEN=fake-key\n')
  scratch = mkdtempSync(join(tmpdir(), 'baori-mcp-package-'))
  folder = join(scratch, 'connector-tracker')
})

after(async () => {
  await server.close()
  project.drop()
  rmSync(scratch, { recursive: true, force: true })
})

const read = (file: string): string => readFileSync(join(folder, file), 'utf8')

void test('AC-2: make:connector --mcp, then connections:accept and connections:record with --package fill the package and no key reaches it', async () => {
  const made = await project.baori('make:connector', 'tracker', '--mcp', server.url)
  assert.equal(made.status, 0, made.text)
  const moved = join(project.root, 'connector-tracker')
  const accepted = await project.baori('connections:accept', 'tracker', '--package', moved)
  assert.equal(accepted.status, 0, accepted.text)
  assert.match(accepted.text, /@baori\/connector-tracker: pinned 2 tools in pinned\.json\./u)
  const recorded = await project.baori(
    'connections:record',
    'tracker',
    'search-issues',
    '--input',
    '{"query":"refund"}',
    '--package',
    moved,
  )
  assert.equal(recorded.status, 0, recorded.text)
  folder = moved
  const pin = JSON.parse(read('pinned.json')) as { connection: string; tools: { tool: string }[] }
  assert.equal(pin.connection, 'tracker')
  assert.deepEqual(
    pin.tools.map(({ tool }) => tool),
    ['create-issue', 'search-issues'],
  )
  const answers = read('answers.json')
  assert.match(answers, /"tool": "search-issues"/u)
  assert.doesNotMatch(`${answers}${read('pinned.json')}${read('package.json')}`, /fake-key/u)
})

void test('AC-2: --package with no folder, or a folder with no MCP server, is refused', async () => {
  const bare = await project.baori('connections:accept', 'tracker', '--package')
  assert.equal(bare.status, 1)
  assert.match(bare.text, /--package needs a folder/u)
  const plain = await project.baori('connections:accept', 'tracker', '--package', 'specs')
  assert.equal(plain.status, 1)
})
