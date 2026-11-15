import assert from 'node:assert/strict'
import { spawnSync } from 'node:child_process'
import { readFileSync, rmSync, writeFileSync } from 'node:fs'
import { join } from 'node:path'
import { after, before, test } from 'node:test'

import { bin, shopCopy } from './cli-harness.js'
import { builtText, doctorOf } from './connectors/zendesk-shop.js'

/** Values planted for the env keys of the four packages, which no output may name. */
const planted = {
  GITHUB_CLIENT_ID: 'planted-github-client-id-5e2c',
  GITHUB_CLIENT_SECRET: 'planted-github-client-secret-8a1f',
  GITHUB_WEBHOOK_SECRET: 'planted-github-webhook-secret-3d7b',
  MAIL_USERNAME: 'planted-mail-username-4f6d',
  MAIL_PASSWORD: 'planted-mail-password-2c9e',
  GOOGLE_WORKSPACE_CLIENT_ID: 'planted-workspace-client-id-1a8e',
  GOOGLE_WORKSPACE_CLIENT_SECRET: 'planted-workspace-client-secret-7c3d',
  ORDERS_DATABASE_URL:
    'postgres://ann:planted-postgres-password-6b1e@db.internal.example:5432/shop',
}

const github = `  workspace: {
    driver: 'google-workspace',
    clientId: env('GOOGLE_WORKSPACE_CLIENT_ID'),
    clientSecret: env('GOOGLE_WORKSPACE_CLIENT_SECRET'),
  },
  github: {
    driver: 'github',
    clientId: env('GITHUB_CLIENT_ID'),
    clientSecret: env('GITHUB_CLIENT_SECRET'),
    repositories: ['octo-example/widgets'],
  },
  mailbox: {
    driver: 'email',
    smtp: { host: 'smtp.example.com', port: 465, tls: 'implicit' },
    imap: { host: 'imap.example.com', port: 993, tls: 'implicit' },
    username: env('MAIL_USERNAME'),
    password: env('MAIL_PASSWORD'),
    from: 'desk@example.com',
  },
  orders: {
    driver: 'postgres',
    url: env('ORDERS_DATABASE_URL'),
    host: 'db.internal.example',
    port: 5432,
    statements: {
      'find-orders': {
        access: 'read',
        sql: 'SELECT id FROM orders WHERE status = $1',
        params: [{ name: 'status', type: 'text' }],
        maxRows: 10,
        maxBytes: 4096,
        timeout: '5s',
        columns: { id: { type: 'bigint', dataClass: 'public' } },
      },
    },
  },
`

let root = ''
let printed = ''

before(() => {
  root = shopCopy()
  const manifest = JSON.parse(readFileSync(join(root, 'package.json'), 'utf8')) as {
    dependencies: Record<string, string>
  }
  manifest.dependencies['@baori/connector-google-workspace'] = '*'
  manifest.dependencies['@baori/connector-github'] = '*'
  manifest.dependencies['@baori/connector-email'] = '*'
  manifest.dependencies['@baori/connector-postgres'] = '*'
  writeFileSync(join(root, 'package.json'), JSON.stringify(manifest, null, 2))
  const connections = join(root, 'config', 'connections.ts')
  const text = readFileSync(connections, 'utf8')
  writeFileSync(connections, text.replace('  slack: {', `${github}  slack: {`))
  const env = { ...process.env, ...planted }
  const run = spawnSync(process.execPath, [bin, 'build'], { cwd: root, encoding: 'utf8', env })
  printed = run.stdout + run.stderr
  assert.equal(run.status, 0, printed)
})

after(() => {
  rmSync(root, { recursive: true, force: true })
})

void test('AC-24: no planted GitHub client secret or webhook secret appears in compiled output, .baori files or doctor output', () => {
  const text = builtText(root) + printed
  assert.ok(text.includes('"scheme": "github"') || text.includes('"scheme":"github"'))
  const env = Object.entries(planted).map(([key, value]) => `${key}=${value}\n`)
  const doctor = doctorOf(root, env.join(''))
  for (const value of Object.values(planted)) {
    assert.ok(!text.includes(value), 'a planted value reached the compiled output')
    assert.ok(!doctor.text.includes(value), 'a planted value reached the doctor output')
  }
})

void test('AC-36: no planted mail username or password appears in compiled output, .baori files or doctor output', () => {
  const text = builtText(root) + printed
  assert.match(text, /"key": ?"MAIL_PASSWORD"/u)
  assert.match(text, /"tls": ?"implicit"/u)
  const env = Object.entries(planted).map(([key, value]) => `${key}=${value}\n`)
  const doctor = doctorOf(root, env.join(''))
  assert.match(doctor.text, /green {2}mailbox \(email, not granted\): ready/u)
  for (const value of [planted.MAIL_USERNAME, planted.MAIL_PASSWORD]) {
    assert.ok(!text.includes(value), 'a planted mail value reached the compiled output')
    assert.ok(!doctor.text.includes(value), 'a planted mail value reached the doctor output')
  }
})

void test('AC-52: no planted Postgres url or password appears in compiled output, .baori files or doctor output', () => {
  const text = builtText(root) + printed
  assert.match(text, /"key": ?"ORDERS_DATABASE_URL"/u)
  assert.match(text, /SELECT id FROM orders WHERE status = \$1/u)
  const env = Object.entries(planted).map(([key, value]) => `${key}=${value}\n`)
  const doctor = doctorOf(root, env.join(''))
  assert.match(doctor.text, /orders \(postgres/u)
  for (const value of [planted.ORDERS_DATABASE_URL, 'planted-postgres-password-6b1e']) {
    assert.ok(!text.includes(value), 'a planted Postgres value reached the compiled output')
    assert.ok(!doctor.text.includes(value), 'a planted Postgres value reached the doctor output')
  }
})

void test('AC-12: no planted Workspace client id or client secret appears in compiled output, .baori files or doctor output', () => {
  const text = builtText(root) + printed
  assert.match(text, /"key": ?"GOOGLE_WORKSPACE_CLIENT_SECRET"/u)
  assert.ok(text.includes('gmail.googleapis.com'))
  const env = Object.entries(planted).map(([key, value]) => `${key}=${value}\n`)
  const doctor = doctorOf(root, env.join(''))
  assert.match(doctor.text, /workspace \(google-workspace/u)
  for (const value of [
    planted.GOOGLE_WORKSPACE_CLIENT_ID,
    planted.GOOGLE_WORKSPACE_CLIENT_SECRET,
  ]) {
    assert.ok(!text.includes(value), 'a planted Workspace value reached the compiled output')
    assert.ok(!doctor.text.includes(value), 'a planted Workspace value reached the doctor output')
  }
})
