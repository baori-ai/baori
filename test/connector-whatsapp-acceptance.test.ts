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

const planted = {
  WHATSAPP_ACCESS_TOKEN: 'EAAplantedwhatsapptoken00000000c4f1',
  WHATSAPP_APP_SECRET: 'plantedmetaappsecret9e3a0000000000',
  WHATSAPP_VERIFY_TOKEN: 'plantedmetaverifytoken51b700000000',
}
const ACCOUNT = '106540352242922'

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
    text.replace('"dependencies": {', '"dependencies": {\n    "@baori/connector-whatsapp": "*",'),
  )
  edit('config/connections.ts', (text) =>
    text.replace(
      '  slack: {',
      `  whatsapp: { driver: 'whatsapp', key: env('WHATSAPP_ACCESS_TOKEN'), account: '${ACCOUNT}' },\n  slack: {`,
    ),
  )
  edit('entries/agents.ts', (text) =>
    text.replace(
      "entry.webhook('zendesk', Triage).signedWith('zendesk')",
      "entry.webhook('zendesk', Triage).signedWith('zendesk')\nentry.webhook('whatsapp-chats', Triage).signedWith('whatsapp').on('message.received')",
    ),
  )
  edit('app/support/agents/triage/agent.yaml', (text) =>
    text.replace(
      "entry: [http, 'webhook:zendesk']",
      "entry: [http, 'webhook:zendesk', webhook:whatsapp-chats]",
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

void test('AC-48: a connection named whatsapp compiles to its package on its one host, signed in by its token', () => {
  const { connections } = compiled('connections.json') as {
    connections: Record<
      string,
      { driver: string; hosts: string[]; signIn?: object; settings: object; env: object[] }
    >
  }
  const connection = connections.whatsapp
  assert.equal(connection?.driver, 'whatsapp')
  assert.deepEqual(connection.hosts, ['graph.facebook.com'])
  assert.deepEqual(connection.signIn, { kind: 'key' })
  assert.deepEqual(connection.settings, { account: ACCOUNT })
})

void test('AC-20: the route verifies the Meta signature over the app secret, nested events on its own number', () => {
  const { routes } = compiled('entries.json') as {
    routes: { source?: string; signing?: Record<string, unknown>; events?: { on?: object } }[]
  }
  const route = routes.find(({ source }) => source === 'whatsapp-chats')
  assert.deepEqual(route?.signing, {
    scheme: 'hmac-sha256',
    connection: 'whatsapp',
    secret: 'WHATSAPP_APP_SECRET',
    tolerance: 300,
    deliveryId: { field: 'id', with: 'status' },
    signatureHeader: 'X-Hub-Signature-256',
    encoding: 'hex',
    prefix: 'sha256=',
    timestamp: false,
    items: {
      path: ['entry', 'changes', 'value'],
      lists: ['messages', 'statuses'],
      keep: ['metadata', 'contacts'],
    },
    verifyToken: 'WHATSAPP_VERIFY_TOKEN',
    account: { field: 'metadata.phone_number_id', id: ACCOUNT },
  })
  assert.deepEqual(Object.keys(route.events?.on ?? {}), ['message.received'])
})

void test('AC-24: no planted Meta token, secret or verify token appears in compiled output, .baori files or doctor output', () => {
  const text = builtText(root) + printed
  assert.match(text, /"key": ?"WHATSAPP_ACCESS_TOKEN"/u)
  const lines = Object.entries(planted).map(([name, value]) => `${name}=${value}\n`)
  const doctor = doctorOf(root, lines.join(''))
  assert.match(doctor.text, /green {2}whatsapp \(whatsapp, granted\): ready/u)
  for (const value of Object.values(planted)) {
    assert.ok(!text.includes(value), 'a planted value reached the compiled output')
    assert.ok(!doctor.text.includes(value), 'a planted value reached doctor')
  }
})

void test('AC-40: Play answers every WhatsApp tool from the fake with no key, the sends included', async () => {
  setToolTable(compiledTools(root))
  useAnswers(root)
  try {
    const sent = await connectorAnswer('whatsapp/send-text', {
      messaging_product: 'whatsapp',
      to: '16505551234',
      type: 'text',
      text: { body: 'On its way.' },
    })
    assert.equal(sent.source, 'fake')
    const read = await connectorAnswer('whatsapp/mark-read', {
      messaging_product: 'whatsapp',
      status: 'read',
      message_id: 'wamid.HBgLMTY1MDU1NTEyMzQVAgASGBQzQTRBNjU5OUFFRTAzODEwMTQ0RgA=',
    })
    assert.equal(read.source, 'fake')
    for (const value of Object.values(planted))
      assert.ok(!JSON.stringify([read, sent]).includes(value))
  } finally {
    setToolTable(undefined)
  }
  const built = Object.keys(compiledTools(root)?.tools ?? {}).filter((name) =>
    name.startsWith('whatsapp/'),
  )
  assert.deepEqual(built.sort(), [
    'whatsapp/mark-read',
    'whatsapp/send-template',
    'whatsapp/send-text',
  ])
})
