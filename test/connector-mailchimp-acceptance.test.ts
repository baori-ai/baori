import assert from 'node:assert/strict'
import { spawnSync } from 'node:child_process'
import { readFileSync, rmSync, writeFileSync } from 'node:fs'
import { join } from 'node:path'
import { after, before, test } from 'node:test'

import { connectorAnswer, useAnswers } from '../packages/baori/src/connectors/fakes/answer.js'
import { setToolTable } from '../packages/baori/src/connectors/tool-table.js'
import { compiledTools } from '../packages/baori/src/connectors/tools-file.js'
import { bin, shopCopy } from './cli-harness.js'
import { builtText, doctorOf } from './connectors/zendesk-shop.js'

const KEY = 'f1planted0mailchimp0key7c3e9a2b-us21'
const SITE = 'us21.api.mailchimp.com'
const ROBIN = 'robin.example@example.com'

let root = ''
let printed = ''

const change = (file: string, from: string, to: string): void => {
  const path = join(root, file)
  writeFileSync(path, readFileSync(path, 'utf8').replace(from, to))
}

before(() => {
  root = shopCopy()
  change(
    'package.json',
    '"dependencies": {',
    '"dependencies": {\n    "@baori/connector-mailchimp": "*",',
  )
  change(
    'config/connections.ts',
    '  slack: {',
    `  mailchimp: { driver: 'mailchimp', site: '${SITE}', key: env('MAILCHIMP_API_KEY') },\n  slack: {`,
  )
  const run = spawnSync(process.execPath, [bin, 'build'], {
    cwd: root,
    encoding: 'utf8',
    env: { ...process.env, MAILCHIMP_API_KEY: KEY },
  })
  printed = run.stdout + run.stderr
  assert.equal(run.status, 0, printed)
})

after(() => {
  rmSync(root, { recursive: true, force: true })
})

void test('AC-27: a mailchimp connection compiles to its data centre host alone, the key a bearer token', () => {
  const { connections } = JSON.parse(
    readFileSync(join(root, '.baori', 'connections.json'), 'utf8'),
  ) as {
    connections: Record<
      string,
      { driver: string; hosts: string[]; server: string; env: object[]; signIn: object }
    >
  }
  const chimp = connections.mailchimp
  assert.equal(chimp?.driver, 'mailchimp')
  assert.deepEqual(chimp.hosts, [SITE])
  assert.equal(chimp.server, `https://${SITE}/3.0`)
  assert.deepEqual(chimp.signIn, { kind: 'key' })
  assert.deepEqual(chimp.env, [{ setting: 'key', key: 'MAILCHIMP_API_KEY', fallback: false }])
})

void test('AC-26: no planted Mailchimp key appears in compiled output or doctor output', () => {
  const text = builtText(root) + printed
  const doctor = doctorOf(root, `MAILCHIMP_API_KEY=${KEY}\n`)
  assert.match(doctor.text, /mailchimp/u)
  for (const value of [KEY, 'f1planted0mailchimp']) {
    assert.equal(text.includes(value), false, 'a planted value reached the compiled output')
    assert.equal(doctor.text.includes(value), false, 'a planted value reached the doctor output')
  }
})

void test('AC-40: Play answers every Mailchimp tool from the fake with no key, the writes included', async () => {
  const asks: Record<string, object> = {
    'get-list': { list_id: 'a6b5da1054' },
    'get-member': { list_id: 'a6b5da1054', subscriber_hash: ROBIN },
    'upsert-member': {
      list_id: 'a6b5da1054',
      subscriber_hash: ROBIN,
      email_address: ROBIN,
      status_if_new: 'pending',
    },
    'tag-member': {
      list_id: 'a6b5da1054',
      subscriber_hash: '52a049bc29ad102b1aa81cb43d668f62',
      tags: [{ name: 'vip', status: 'active' }],
    },
    'list-campaigns': { status: 'sent', count: 5 },
  }
  setToolTable(compiledTools(root))
  useAnswers(root)
  try {
    for (const [tool, input] of Object.entries(asks)) {
      const answer = await connectorAnswer(`mailchimp/${tool}`, input)
      assert.equal(answer.source, 'fake', tool)
      assert.equal(JSON.stringify(answer).includes(KEY), false, tool)
    }
  } finally {
    setToolTable(undefined)
  }
  const built = Object.keys(compiledTools(root)?.tools ?? {}).filter((name) =>
    name.startsWith('mailchimp/'),
  )
  assert.equal(built.length, 5)
})
