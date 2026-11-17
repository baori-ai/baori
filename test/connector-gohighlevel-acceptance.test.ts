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
  GOHIGHLEVEL_TOKEN: 'pit-planted-gohighlevel-token-5d2e',
  GOHIGHLEVEL_WEBHOOK_PUBLIC_KEY: 'planted-gohighlevel-key-8a1f',
}
const LOCATION = 'exampleLocation01'
const PUBLISHED =
  '-----BEGIN PUBLIC KEY-----\nMCowBQYDK2VwAyEAi2HR1srL4o18O8BRa7gVJY7G7bupbN3H9AwJrHCDiOg=\n-----END PUBLIC KEY-----\n'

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
      '"dependencies": {\n    "@baori/connector-gohighlevel": "*",',
    ),
  )
  edit('config/connections.ts', (text) =>
    text.replace(
      '  slack: {',
      `  gohighlevel: { driver: 'gohighlevel', key: env('GOHIGHLEVEL_TOKEN'), account: '${LOCATION}' },\n  slack: {`,
    ),
  )
  edit('entries/agents.ts', (text) =>
    text.replace(
      "entry.webhook('zendesk', Triage).signedWith('zendesk')",
      "entry.webhook('zendesk', Triage).signedWith('zendesk')\nentry.webhook('gohighlevel-leads', Triage).signedWith('gohighlevel').on('ContactCreate')",
    ),
  )
  edit('app/support/agents/triage/agent.yaml', (text) =>
    text.replace(
      "entry: [http, 'webhook:zendesk']",
      "entry: [http, 'webhook:zendesk', webhook:gohighlevel-leads]",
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

void test('AC-48: a connection named gohighlevel compiles and resolves to its package on its one host', () => {
  const { connections } = compiled('connections.json') as {
    connections: Record<
      string,
      { driver: string; hosts: string[]; headers?: object; env: object[] }
    >
  }
  const connection = connections.gohighlevel
  assert.equal(connection?.driver, 'gohighlevel')
  assert.deepEqual(connection.hosts, ['services.leadconnectorhq.com'])
  assert.deepEqual(connection.headers, { Version: '2021-07-28' })
  assert.deepEqual(connection.env, [{ setting: 'key', key: 'GOHIGHLEVEL_TOKEN', fallback: false }])
})

void test('AC-20: the route is verified as ed25519 with the published key, webhookId and the location', () => {
  const { routes } = compiled('entries.json') as {
    routes: { source?: string; signing?: Record<string, unknown>; events?: { on: object } }[]
  }
  const route = routes.find(({ source }) => source === 'gohighlevel-leads')
  const signing = Object.fromEntries(
    Object.entries(route?.signing ?? {}).filter(([field]) => field !== 'events'),
  )
  assert.deepEqual(signing, {
    scheme: 'ed25519',
    connection: 'gohighlevel',
    secret: 'GOHIGHLEVEL_WEBHOOK_PUBLIC_KEY',
    tolerance: 300,
    deliveryId: { field: 'webhookId' },
    publicKey: PUBLISHED,
    account: { field: 'locationId', id: LOCATION },
  })
  assert.deepEqual(Object.keys(route?.events?.on ?? {}), ['ContactCreate'])
})

void test('AC-24: no planted GoHighLevel token or key appears in compiled output, .baori files or doctor output', () => {
  const text = builtText(root) + printed
  assert.match(text, /"key": ?"GOHIGHLEVEL_TOKEN"/u)
  const doctor = doctorOf(root, `GOHIGHLEVEL_TOKEN=${planted.GOHIGHLEVEL_TOKEN}\n`)
  assert.match(doctor.text, /gohighlevel/u)
  assert.doesNotMatch(doctor.text, /GOHIGHLEVEL_WEBHOOK_PUBLIC_KEY not set/u)
  for (const value of Object.values(planted)) {
    assert.ok(!text.includes(value), 'a planted value reached the compiled output')
    assert.ok(!doctor.text.includes(value), 'a planted value reached the doctor output')
  }
})

const playCalls: readonly (readonly [string, object])[] = [
  ['get-contact', { contactId: 'exampleContact501' }],
  ['search-contacts', { locationId: LOCATION, query: 'robin', pageLimit: 20 }],
  ['get-opportunity', { id: 'exampleOpportunity801' }],
  ['search-opportunities', { location_id: LOCATION, status: 'open' }],
  ['create-contact', { locationId: LOCATION, email: 'new@example.com' }],
  ['update-contact', { contactId: 'exampleContact502', phone: '+1 555 0199' }],
  ['create-note', { contactId: 'exampleContact501', body: 'Called back.' }],
  ['add-tags', { contactId: 'exampleContact501', tags: ['vip'] }],
]

void test('AC-40: Play answers every GoHighLevel tool from the fake with no key', async () => {
  setToolTable(compiledTools(root))
  useAnswers(root)
  try {
    for (const [tool, input] of playCalls) {
      const answer = await connectorAnswer(`gohighlevel/${tool}`, input)
      assert.equal(answer.source, 'fake', tool)
      assert.ok(!JSON.stringify(answer.output).includes(planted.GOHIGHLEVEL_TOKEN), tool)
    }
  } finally {
    setToolTable(undefined)
  }
  const built = Object.keys(compiledTools(root)?.tools ?? {}).filter((name) =>
    name.startsWith('gohighlevel/'),
  )
  assert.deepEqual(built.sort(), playCalls.map(([tool]) => `gohighlevel/${tool}`).sort())
})
