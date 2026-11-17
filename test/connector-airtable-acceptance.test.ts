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

const secrets = {
  AIRTABLE_TOKEN: 'patPlantedAirtable.4e8c0123456789abcdefsecret',
  AIRTABLE_WEBHOOK_MAC_SECRET: 'planted_airtable-mac-secret-7a',
}
const where = { baseId: 'appFixture0000001', tableIdOrName: 'Tasks' }

let project = ''
let output = ''

const change = (file: string, from: string, to: string): void => {
  const path = join(project, file)
  writeFileSync(path, readFileSync(path, 'utf8').replace(from, to))
}

const built = (name: string): unknown =>
  JSON.parse(readFileSync(join(project, '.baori', name), 'utf8'))

before(() => {
  project = triageCopy()
  change(
    'package.json',
    '"dependencies": {',
    '"dependencies": {\n    "@baori/connector-airtable": "*",',
  )
  change(
    'config/connections.ts',
    '  slack: {',
    "  airtable: { driver: 'airtable', key: env('AIRTABLE_TOKEN'), account: 'appFixture0000001' },\n  slack: {",
  )
  change(
    'entries/agents.ts',
    "entry.webhook('zendesk', Triage).signedWith('zendesk')",
    "entry.webhook('zendesk', Triage).signedWith('zendesk')\nentry.webhook('airtable-changes', Triage).signedWith('airtable').on('webhook.ping')",
  )
  change(
    'app/support/agents/triage/agent.yaml',
    "entry: [http, 'webhook:zendesk']",
    "entry: [http, 'webhook:zendesk', webhook:airtable-changes]",
  )
  const run = spawnSync(process.execPath, [bin, 'build'], {
    cwd: project,
    encoding: 'utf8',
    env: { ...process.env, ...secrets },
  })
  output = run.stdout + run.stderr
  assert.equal(run.status, 0, output)
})

after(() => {
  rmSync(project, { recursive: true, force: true })
})

void test('AC-24: an airtable connection compiles to api.airtable.com, its token a bearer token', () => {
  const { connections } = built('connections.json') as {
    connections: Record<string, Record<string, unknown>>
  }
  const airtable = connections.airtable
  assert.equal(airtable?.driver, 'airtable')
  assert.deepEqual(airtable.hosts, ['api.airtable.com'])
  assert.deepEqual(airtable.signIn, { kind: 'key' })
  assert.equal(airtable.server, 'https://api.airtable.com')
})

void test('AC-20: the route checks the MAC in hex after its prefix, keyed with the decoded secret, for its own base', () => {
  const { routes } = built('entries.json') as {
    routes: { source?: string; signing?: object; events?: { on?: object } }[]
  }
  const route = routes.find((one) => one.source === 'airtable-changes')
  assert.deepEqual(route?.signing, {
    scheme: 'hmac-sha256',
    connection: 'airtable',
    secret: 'AIRTABLE_WEBHOOK_MAC_SECRET',
    tolerance: 300,
    deliveryId: { field: 'timestamp' },
    signatureHeader: 'X-Airtable-Content-MAC',
    encoding: 'hex',
    prefix: 'hmac-sha256=',
    timestamp: false,
    secretEncoding: 'base64',
    account: { field: 'base.id', id: 'appFixture0000001' },
  })
  assert.deepEqual(Object.keys(route.events?.on ?? {}), ['webhook.ping'])
})

void test('AC-26: neither planted secret appears in the build, the .baori files or doctor', () => {
  const text = builtText(project) + output
  assert.match(text, /"key": ?"AIRTABLE_TOKEN"/u)
  const env = Object.entries(secrets)
    .map(([name, value]) => `${name}=${value}\n`)
    .join('')
  const doctor = doctorOf(project, env).text
  assert.match(doctor, /airtable/u)
  for (const value of [...Object.values(secrets), 'patPlantedAirtable']) {
    assert.equal(text.includes(value), false, 'a planted secret reached the build')
    assert.equal(doctor.includes(value), false, 'a planted secret reached doctor')
  }
})

void test('AC-40: Play answers all seven Airtable tools from the fake with no key, writes included', async () => {
  const inputs: [string, object][] = [
    ['list-records', { ...where, filterByFormula: "{Status} = 'Todo'", pageSize: 2 }],
    ['get-record', { ...where, recordId: 'recFixture0000001' }],
    ['create-records', { ...where, records: [{ fields: { Name: 'Play' } }] }],
    [
      'update-records',
      { ...where, records: [{ id: 'recFixture0000002', fields: { Status: 'Todo' } }] },
    ],
    ['list-bases', {}],
    ['get-base-schema', { baseId: where.baseId }],
    ['list-webhook-payloads', { baseId: where.baseId, webhookId: 'achFixture0000001' }],
  ]
  setToolTable(compiledTools(project))
  useAnswers(project)
  try {
    for (const [tool, input] of inputs) {
      const answer = await connectorAnswer(`airtable/${tool}`, input)
      assert.equal(answer.source, 'fake', tool)
      const said = JSON.stringify(answer)
      assert.ok(
        Object.values(secrets).every((value) => !said.includes(value)),
        tool,
      )
    }
  } finally {
    setToolTable(undefined)
  }
  const names = Object.keys(compiledTools(project)?.tools ?? {})
  assert.equal(names.filter((name) => name.startsWith('airtable/')).length, 7)
})
