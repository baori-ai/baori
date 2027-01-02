import assert from 'node:assert/strict'
import { spawnSync } from 'node:child_process'
import { cpSync, mkdtempSync, readFileSync, realpathSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { test } from 'node:test'

import { bin, repo, shop } from './cli-harness.js'

/** A bare environment: the path, and the home Go keeps its module cache under, so doctor can build the guard. */
const environment = { PATH: process.env.PATH ?? '', HOME: process.env.HOME ?? '' }

const doctor = (cwd: string) =>
  spawnSync(process.execPath, [bin, 'doctor'], { cwd, encoding: 'utf8', env: environment })

/** The test key help of the model and connector packages (AC-201), printed under a grey row's Fix line. */
const ANTHROPIC_TEST_KEY =
  '  Test key: In the Claude Console open the API keys page and click Create key. Name it, choose a test workspace as ' +
  'its scope, set a short expiry, and copy the key, which is shown once. Keep the workspace spend limit low.'
const SLACK_TEST_KEY =
  '  Test key: Use a free workspace or developer sandbox. On the Slack apps page click Create New App, pick the ' +
  'workspace, open OAuth and Permissions, add only the Bot Token Scopes you need, click Install to Workspace, then ' +
  'copy the token under OAuth Tokens, which starts with xoxb.'
const ZENDESK_TEST_KEY =
  '  Test key: Use a Zendesk trial or sandbox account. In Admin Center open Apps and integrations, then APIs, then ' +
  'OAuth clients, and click Add OAuth client. Choose the client kind, set the redirect URL and scopes, then copy the ' +
  'secret, which is shown once.'

void test('AC-11: Acme Shop with an empty .env shows a dot per connection, and a set key turns its row green', () => {
  const build = spawnSync(process.execPath, [bin, 'build'], { cwd: shop, encoding: 'utf8' })
  assert.equal(build.status, 0, build.stderr)
  const root = mkdtempSync(join(tmpdir(), 'baori-acme-doctor-'))
  try {
    cpSync(join(shop, '.baori'), join(root, '.baori'), { recursive: true })
    cpSync(join(shop, 'package.json'), join(root, 'package.json'))
    for (const name of ['model-anthropic', 'connector-slack', 'connector-zendesk']) {
      cpSync(join(repo, 'packages', name), join(root, 'node_modules/@baori', name), {
        recursive: true,
      })
    }
    writeFileSync(join(root, '.env'), '')
    const grey = doctor(root)
    assert.equal(grey.status, 1, grey.stderr)
    const db = join(realpathSync(root), 'storage/baori.db')
    const store = [
      'Store:',
      `● green  ${db} (embedded, schema 0 of 14): not created yet; the guard creates it on first start`,
      'Memory:',
      '● embedded: kept across a restart',
      'Knowledge:',
      '○ embedded: searches by words; by meaning is off: the embedded store searches by words ' +
        'only; search by meaning needs the Postgres store with the vector extension',
    ]
    const signIns = [
      'Sign-ins:',
      `○ grey  the sign-ins were not read: guard store sign-in: guard serve: storage/ is not in .gitignore, so the store file ${db} could be committed; add the line storage/ to .gitignore, or run baori build, which adds it`,
    ]
    const webhooks = [
      'Webhooks:',
      '○ zendesk: webhook /webhooks/zendesk is registered by hand in the vendor settings.',
      "  Paste in the vendor's webhook settings for zendesk:",
      "    Address: <the guard's public address, set with --console>/webhooks/zendesk",
      '    Events: every event it sends',
      '    Its package declares no registration through the vendor API.',
    ]
    const rows = grey.stdout.trim().split('\n')
    assert.deepEqual(rows, [
      'Connections, judged for live mode:',
      '○ grey  anthropic (anthropic, granted): ANTHROPIC_API_KEY not set',
      '  Fix: Set ANTHROPIC_API_KEY in .env or the environment, then run baori doctor again.',
      ANTHROPIC_TEST_KEY,
      '○ grey  carrier (http, not granted): CARRIER_TOKEN not set',
      '  Fix: Set CARRIER_TOKEN in .env or the environment, then run baori doctor again.',
      '● green  drive (fakes, granted): ready',
      '● green  payments (fakes, granted): ready',
      '● green  shop (fakes, granted): ready',
      '○ grey  slack (slack, not granted): SLACK_BOT_TOKEN not set',
      '  Fix: Set SLACK_BOT_TOKEN in .env or the environment, then run baori doctor again.',
      SLACK_TEST_KEY,
      '○ grey  zendesk (webhook, granted): ZENDESK_WEBHOOK_SECRET not set',
      '  Fix: Set ZENDESK_WEBHOOK_SECRET in .env or the environment, then run baori doctor again.',
      '○ grey  zendesk-tickets (zendesk, not granted): ZENDESK_CLIENT_ID not set, ZENDESK_CLIENT_SECRET not set',
      '  Fix: Set ZENDESK_CLIENT_ID and ZENDESK_CLIENT_SECRET in .env or the environment, then run baori doctor again.',
      ZENDESK_TEST_KEY,
      ...store,
      ...signIns,
      ...webhooks,
      'A granted connection is grey, so live mode is not ready.',
    ])
    writeFileSync(
      join(root, '.env'),
      'CARRIER_TOKEN=set-for-the-test\nANTHROPIC_API_KEY=set-for-the-test\n' +
        'ZENDESK_WEBHOOK_SECRET=set-for-the-test\nZENDESK_CLIENT_ID=set-for-the-test\n' +
        'ZENDESK_CLIENT_SECRET=set-for-the-test\n',
    )
    const green = doctor(root)
    assert.equal(green.status, 0, green.stderr)
    assert.deepEqual(green.stdout.trim().split('\n'), [
      rows[0],
      '● green  anthropic (anthropic, granted): ready',
      '● green  carrier (http, not granted): ready',
      ...rows.slice(6, 12),
      '● green  zendesk (webhook, granted): ready',
      '● green  zendesk-tickets (zendesk, not granted): ready, and baori doctor lists which of its tools a live run calls',
      ...store,
      ...signIns,
      ...webhooks,
    ])
  } finally {
    rmSync(root, { recursive: true, force: true })
  }
})

void test('AC-26: Acme Shop builds with no compile warning, only its deliberate public route noted', () => {
  const run = spawnSync(process.execPath, [bin, 'build', '--json'], { cwd: shop, encoding: 'utf8' })
  assert.equal(run.status, 0, run.stderr)
  const built = JSON.parse(run.stdout) as {
    agents: { name: string; warnings: unknown[] }[]
    entryWarnings: { file: string }[]
  }
  assert.deepEqual(
    built.agents.map(({ name, warnings }) => [name, warnings.length]),
    [
      ['fraud-check', 0],
      ['nightly-report', 0],
      ['order-status', 0],
      ['refund', 0],
    ],
  )
  assert.deepEqual(
    built.entryWarnings.map(({ file }) => file),
    ['entries/agents.ts'],
  )
})

void test('AC-62: baori doctor --help, the command page and the sign-in guide each name --url, --key and BAORI_GUARD_URL', () => {
  const help = spawnSync(process.execPath, [bin, 'doctor', '--help'], {
    cwd: repo,
    encoding: 'utf8',
    env: environment,
  })
  assert.equal(help.status, 0, help.stderr)
  const api = readFileSync(join(repo, 'docs/modules/framework/features/cli/api.md'), 'utf8')
  const guide = readFileSync(join(repo, 'docs/instructions/connectors/sign-in.md'), 'utf8')
  const said = {
    help: help.stdout,
    api: /^## `baori doctor .*?(?=^## )/msu.exec(api)?.[0] ?? '',
    guide: guide.split('\n').find((line) => line.startsWith('`baori doctor` shows')) ?? '',
  }
  for (const [where, text] of Object.entries(said))
    for (const name of ['--url', '--key', 'BAORI_GUARD_URL'])
      assert.ok(text.includes(name), `${where} does not name ${name}`)
})
