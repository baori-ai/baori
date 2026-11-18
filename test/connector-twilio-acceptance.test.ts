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
  TWILIO_API_KEY_SID: 'SKplantedtwiliokeysid000000000000a',
  TWILIO_API_KEY_SECRET: 'plantedtwiliosecret5b1c0000000000',
  TWILIO_AUTH_TOKEN: 'plantedtwilioauthtoken7d2e00000000',
}
const ACCOUNT = 'AC0123456789abcdef0123456789abcdef'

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
    text.replace('"dependencies": {', '"dependencies": {\n    "@baori/connector-twilio": "*",'),
  )
  edit('config/connections.ts', (text) =>
    text.replace(
      '  slack: {',
      `  twilio: { driver: 'twilio', key: env('TWILIO_API_KEY_SID'), secret: env('TWILIO_API_KEY_SECRET'), account: '${ACCOUNT}' },\n  slack: {`,
    ),
  )
  edit('entries/agents.ts', (text) =>
    text.replace(
      "entry.webhook('zendesk', Triage).signedWith('zendesk')",
      "entry.webhook('zendesk', Triage).signedWith('zendesk')\nentry.webhook('twilio-texts', Triage).signedWith('twilio').on('message.received')",
    ),
  )
  edit('app/support/agents/triage/agent.yaml', (text) =>
    text.replace(
      "entry: [http, 'webhook:zendesk']",
      "entry: [http, 'webhook:zendesk', webhook:twilio-texts]",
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

void test('AC-48: a connection named twilio compiles to its package on its one host, signed in by basic auth', () => {
  const { connections } = compiled('connections.json') as {
    connections: Record<
      string,
      { driver: string; hosts: string[]; signIn?: object; settings: object; env: object[] }
    >
  }
  const connection = connections.twilio
  assert.equal(connection?.driver, 'twilio')
  assert.deepEqual(connection.hosts, ['api.twilio.com'])
  assert.deepEqual(connection.signIn, { kind: 'key', basic: true })
  assert.deepEqual(connection.settings, { account: ACCOUNT })
})

void test('AC-20: the route verifies with the twilio scheme over the auth token, on its own account', () => {
  const { routes } = compiled('entries.json') as {
    routes: { source?: string; signing?: Record<string, unknown>; events?: { on?: object } }[]
  }
  const route = routes.find(({ source }) => source === 'twilio-texts')
  assert.deepEqual(route?.signing, {
    scheme: 'twilio',
    connection: 'twilio',
    secret: 'TWILIO_AUTH_TOKEN',
    tolerance: 300,
    deliveryId: { header: 'I-Twilio-Idempotency-Token' },
    account: { field: 'AccountSid', id: ACCOUNT },
  })
  assert.deepEqual(Object.keys(route.events?.on ?? {}), ['message.received'])
})

void test('AC-24: no planted Twilio key, secret or token appears in compiled output, .baori files or doctor output', () => {
  const text = builtText(root) + printed
  assert.match(text, /"key": ?"TWILIO_API_KEY_SID"/u)
  const lines = Object.entries(planted).map(([name, value]) => `${name}=${value}\n`)
  const doctor = doctorOf(root, lines.join(''))
  assert.match(doctor.text, /green {2}twilio \(twilio, granted\): ready/u)
  for (const value of Object.values(planted)) {
    assert.ok(!text.includes(value), 'a planted value reached the compiled output')
    assert.ok(!doctor.text.includes(value), 'a planted value reached doctor')
  }
})

void test('AC-40: Play answers every Twilio tool from the fake with no key, the SMS included', async () => {
  setToolTable(compiledTools(root))
  useAnswers(root)
  try {
    const read = await connectorAnswer('twilio/get-message', {
      Sid: 'SM1342fe1b2c904d1ab04f0fc7a58abca9',
    })
    assert.equal(read.source, 'fake')
    const sent = await connectorAnswer('twilio/send-sms', {
      To: '+14017122661',
      From: '+15558675310',
      Body: 'On its way.',
    })
    assert.equal(sent.source, 'fake')
    for (const value of Object.values(planted))
      assert.ok(!JSON.stringify([read, sent]).includes(value))
  } finally {
    setToolTable(undefined)
  }
  const built = Object.keys(compiledTools(root)?.tools ?? {}).filter((name) =>
    name.startsWith('twilio/'),
  )
  assert.deepEqual(built.sort(), ['twilio/get-message', 'twilio/list-messages', 'twilio/send-sms'])
})
