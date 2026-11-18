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
  CALENDLY_API_TOKEN: 'eyJplanted.calendlyPersonalToken9b2f.sig',
  CALENDLY_WEBHOOK_SIGNING_KEY: 'planted_calendly-signing-key-5d1c',
}
const EVENT = 'GBGBDCAADAEDCRZ2'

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
    text.replace('"dependencies": {', '"dependencies": {\n    "@baori/connector-calendly": "*",'),
  )
  edit('config/connections.ts', (text) =>
    text.replace(
      '  slack: {',
      "  calendly: { driver: 'calendly', key: env('CALENDLY_API_TOKEN') },\n  slack: {",
    ),
  )
  edit('entries/agents.ts', (text) =>
    text.replace(
      "entry.webhook('zendesk', Triage).signedWith('zendesk')",
      "entry.webhook('zendesk', Triage).signedWith('zendesk')\nentry.webhook('calendly-bookings', Triage).signedWith('calendly').on('invitee.created', 'invitee.canceled')",
    ),
  )
  edit('app/support/agents/triage/agent.yaml', (text) =>
    text.replace(
      "entry: [http, 'webhook:zendesk']",
      "entry: [http, 'webhook:zendesk', webhook:calendly-bookings]",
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

void test('AC-24: a connection named calendly compiles to its one host, its token a bearer token', () => {
  const { connections } = compiled('connections.json') as {
    connections: Record<
      string,
      { driver: string; hosts: string[]; signIn?: object; server?: string }
    >
  }
  const connection = connections.calendly
  assert.equal(connection?.driver, 'calendly')
  assert.deepEqual(connection.hosts, ['api.calendly.com'])
  assert.deepEqual(connection.signIn, { kind: 'key' })
  assert.equal(connection.server, 'https://api.calendly.com')
})

void test("AC-20: the route reads Stripe's form from Calendly's header and keys each event by its time and type", () => {
  const { routes } = compiled('entries.json') as {
    routes: { source?: string; signing?: Record<string, unknown>; events?: { on?: object } }[]
  }
  const route = routes.find(({ source }) => source === 'calendly-bookings')
  assert.deepEqual(route?.signing, {
    scheme: 'stripe',
    connection: 'calendly',
    secret: 'CALENDLY_WEBHOOK_SIGNING_KEY',
    tolerance: 300,
    deliveryId: { field: 'created_at', with: 'event' },
    signatureHeader: 'Calendly-Webhook-Signature',
  })
  assert.deepEqual(Object.keys(route.events?.on ?? {}), ['invitee.created', 'invitee.canceled'])
})

void test('AC-26: no planted token or signing key appears in compiled output, .baori files or doctor output', () => {
  const text = builtText(root) + printed
  assert.match(text, /"key": ?"CALENDLY_API_TOKEN"/u)
  const lines = Object.entries(planted).map(([name, value]) => `${name}=${value}\n`)
  const doctor = doctorOf(root, lines.join(''))
  assert.match(doctor.text, /calendly/u)
  for (const value of [...Object.values(planted), 'calendlyPersonalToken']) {
    assert.ok(!text.includes(value), 'a planted value reached the compiled output')
    assert.ok(!doctor.text.includes(value), 'a planted value reached doctor')
  }
})

void test('AC-40: Play answers every Calendly tool from the fake with no key, the writes included', async () => {
  const asks: Record<string, object> = {
    'get-current-user': {},
    'list-scheduled-events': { user: 'https://api.calendly.com/users/AAAAAAAAAAAAAAAA', count: 5 },
    'get-scheduled-event': { uuid: EVENT },
    'list-event-invitees': { uuid: EVENT },
    'cancel-scheduled-event': { uuid: EVENT, reason: 'Double booked.' },
    'create-scheduling-link': {
      max_event_count: '1',
      owner: 'https://api.calendly.com/event_types/CCCCCCCCCCCCCCCC',
      owner_type: 'EventType',
    },
  }
  setToolTable(compiledTools(root))
  useAnswers(root)
  try {
    for (const [tool, input] of Object.entries(asks)) {
      const answer = await connectorAnswer(`calendly/${tool}`, input)
      assert.equal(answer.source, 'fake', tool)
      for (const value of Object.values(planted))
        assert.equal(JSON.stringify(answer).includes(value), false, tool)
    }
  } finally {
    setToolTable(undefined)
  }
  const built = Object.keys(compiledTools(root)?.tools ?? {}).filter((name) =>
    name.startsWith('calendly/'),
  )
  assert.equal(built.length, 6)
})
