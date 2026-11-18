import assert from 'node:assert/strict'
import { spawnSync } from 'node:child_process'
import { readFileSync, rmSync, writeFileSync } from 'node:fs'
import { join } from 'node:path'
import { after, before, test } from 'node:test'

import { connectorAnswer, useAnswers } from '../packages/baori/src/connectors/fakes/answer.js'
import { setToolTable } from '../packages/baori/src/connectors/tool-table.js'
import { compiledTools } from '../packages/baori/src/connectors/tools-file.js'
import { bin, triageCopy } from './cli-harness.js'
import { builtText, doctorOf } from './connectors/zendesk-shop.js'

const planted = { PERSPECTIVE_TOKEN: 'psk-planted-perspective-key-3e9b' }

let root = ''
let printed = ''

const edit = (file: string, change: (text: string) => string): void => {
  writeFileSync(join(root, file), change(readFileSync(join(root, file), 'utf8')))
}

const compiled = (name: string): unknown =>
  JSON.parse(readFileSync(join(root, '.baori', name), 'utf8'))

before(() => {
  root = triageCopy()
  edit('package.json', (text) =>
    text.replace(
      '"dependencies": {',
      '"dependencies": {\n    "@baori/connector-perspective": "*",',
    ),
  )
  edit('config/connections.ts', (text) =>
    text.replace(
      '  slack: {',
      "  perspective: { driver: 'perspective', key: env('PERSPECTIVE_TOKEN') },\n  slack: {",
    ),
  )
  edit('entries/agents.ts', (text) =>
    text.replace(
      "entry.webhook('zendesk', Triage).signedWith('zendesk')",
      "entry.webhook('zendesk', Triage).signedWith('zendesk')\nentry.webhook('perspective-leads', Triage).signedWith('perspective')",
    ),
  )
  edit('app/support/agents/triage/agent.yaml', (text) =>
    text.replace(
      "entry: [http, 'webhook:zendesk']",
      "entry: [http, 'webhook:zendesk', webhook:perspective-leads]",
    ),
  )
  const env = { ...process.env, ...planted }
  const run = spawnSync(process.execPath, [bin, 'build'], { cwd: root, encoding: 'utf8', env })
  printed = run.stdout + run.stderr
  assert.equal(run.status, 0, printed)
})

after(() => {
  rmSync(root, { recursive: true, force: true })
})

void test('AC-48: a connection named perspective compiles and resolves to its package on its one host', () => {
  const { connections } = compiled('connections.json') as {
    connections: Record<string, { driver: string; hosts: string[]; signIn?: object; env: object[] }>
  }
  const connection = connections.perspective
  assert.equal(connection?.driver, 'perspective')
  assert.deepEqual(connection.hosts, ['api.perspective.co'])
  assert.deepEqual(connection.signIn, { kind: 'key', header: 'x-perspective-api-key' })
  assert.deepEqual(connection.env, [{ setting: 'key', key: 'PERSPECTIVE_TOKEN', fallback: false }])
})

void test('AC-20: the route is an unsigned hint fetched with get-contact by contactId, with no secret or events', () => {
  const { routes } = compiled('entries.json') as {
    routes: { source?: string; signing?: Record<string, unknown>; events?: object }[]
  }
  const route = routes.find(({ source }) => source === 'perspective-leads')
  assert.deepEqual(route?.signing, {
    scheme: 'hint',
    connection: 'perspective',
    tolerance: 300,
    deliveryId: { field: 'contactId' },
    fetch: 'get-contact',
  })
  assert.equal(route.events, undefined)
})

void test('AC-24: no planted Perspective key appears in compiled output, .baori files or doctor output', () => {
  const text = builtText(root) + printed
  assert.match(text, /"key": ?"PERSPECTIVE_TOKEN"/u)
  const doctor = doctorOf(root, `PERSPECTIVE_TOKEN=${planted.PERSPECTIVE_TOKEN}\n`)
  assert.match(doctor.text, /perspective/u)
  assert.match(doctor.text, /green {2}perspective \(perspective, granted\): ready/u)
  assert.ok(
    !text.includes(planted.PERSPECTIVE_TOKEN),
    'the planted key reached the compiled output',
  )
  assert.ok(!doctor.text.includes(planted.PERSPECTIVE_TOKEN), 'the planted key reached doctor')
})

void test('AC-40: Play answers the Perspective tool from the fake with no key', async () => {
  setToolTable(compiledTools(root))
  useAnswers(root)
  try {
    const input = { funnelId: 'fnl_example01', contactId: 'cnt_example501' }
    const answer = await connectorAnswer('perspective/get-contact', input)
    assert.equal(answer.source, 'fake')
    assert.ok(!JSON.stringify(answer.output).includes(planted.PERSPECTIVE_TOKEN))
  } finally {
    setToolTable(undefined)
  }
  const built = Object.keys(compiledTools(root)?.tools ?? {}).filter((name) =>
    name.startsWith('perspective/'),
  )
  assert.deepEqual(built, ['perspective/get-contact'])
})
