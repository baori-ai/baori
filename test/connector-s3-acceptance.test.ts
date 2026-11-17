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

const KEY = 'AKIDPLANTEDS3KEY7C3E'
const SECRET = 'planted-s3-secret-9vT3QmZx81'
const SITE = 'objects.example-storage.com'
const NOVEMBER = 'reports/2026/november.csv'

let root = ''
let printed = ''

const change = (file: string, from: string, to: string): void => {
  const path = join(root, file)
  writeFileSync(path, readFileSync(path, 'utf8').replace(from, to))
}

before(() => {
  root = shopCopy()
  change('package.json', '"dependencies": {', '"dependencies": {\n    "@baori/connector-s3": "*",')
  change(
    'config/connections.ts',
    '  slack: {',
    `  reports: { driver: 's3', site: '${SITE}', account: 'example-reports', region: 'auto', addressing: 'path', key: env('AWS_ACCESS_KEY_ID'), secret: env('AWS_SECRET_ACCESS_KEY') },\n  slack: {`,
  )
  const run = spawnSync(process.execPath, [bin, 'build'], {
    cwd: root,
    encoding: 'utf8',
    env: { ...process.env, AWS_ACCESS_KEY_ID: KEY, AWS_SECRET_ACCESS_KEY: SECRET },
  })
  printed = run.stdout + run.stderr
  assert.equal(run.status, 0, printed)
})

after(() => {
  rmSync(root, { recursive: true, force: true })
})

void test('AC-66: an s3 connection compiles to its one endpoint, its bucket, region and addressing, signed with sigv4', () => {
  const { connections } = JSON.parse(
    readFileSync(join(root, '.baori', 'connections.json'), 'utf8'),
  ) as {
    connections: Record<
      string,
      {
        driver: string
        hosts: string[]
        server: string
        env: object[]
        signIn: object
        settings: object
      }
    >
  }
  const reports = connections.reports
  assert.equal(reports?.driver, 's3')
  assert.deepEqual(reports.hosts, [SITE])
  assert.equal(reports.server, `https://${SITE}`)
  assert.deepEqual(reports.signIn, { kind: 'key', sigv4: 's3' })
  assert.deepEqual(reports.settings, {
    site: SITE,
    account: 'example-reports',
    region: 'auto',
    addressing: 'path',
  })
  assert.deepEqual(reports.env, [
    { setting: 'key', key: 'AWS_ACCESS_KEY_ID', fallback: false },
    { setting: 'secret', key: 'AWS_SECRET_ACCESS_KEY', fallback: false },
  ])
})

void test('AC-28: no planted S3 key or secret appears in compiled output or doctor output', () => {
  const text = builtText(root) + printed
  const doctor = doctorOf(root, `AWS_ACCESS_KEY_ID=${KEY}\nAWS_SECRET_ACCESS_KEY=${SECRET}\n`)
  assert.match(doctor.text, /reports/u)
  for (const value of [KEY, SECRET]) {
    assert.equal(text.includes(value), false, 'a planted value reached the compiled output')
    assert.equal(doctor.text.includes(value), false, 'a planted value reached the doctor output')
  }
})

void test('AC-40: Play answers every S3 tool from the fake with no key, the put included', async () => {
  const asks: Record<string, object> = {
    'get-object': { Key: NOVEMBER },
    'head-object': { Key: NOVEMBER },
    'list-objects': { prefix: 'reports/', 'max-keys': 10 },
    'put-object': { Key: 'notes/today.txt', body: 'hello' },
  }
  setToolTable(compiledTools(root))
  useAnswers(root)
  try {
    for (const [tool, input] of Object.entries(asks)) {
      const answer = await connectorAnswer(`reports/${tool}`, input)
      assert.equal(answer.source, 'fake', tool)
      assert.equal(JSON.stringify(answer).includes(SECRET), false, tool)
    }
  } finally {
    setToolTable(undefined)
  }
  const built = Object.keys(compiledTools(root)?.tools ?? {}).filter((name) =>
    name.startsWith('reports/'),
  )
  assert.equal(built.length, 4)
})
