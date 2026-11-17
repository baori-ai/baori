import assert from 'node:assert/strict'
import { spawnSync } from 'node:child_process'
import { cpSync, mkdtempSync, realpathSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { test } from 'node:test'

import { bin, repo, shop } from './cli-harness.js'

/** A bare environment: the path, and the home Go keeps its module cache under, so doctor can build the guard. */
const environment = { PATH: process.env.PATH ?? '', HOME: process.env.HOME ?? '' }

const doctor = (cwd: string) =>
  spawnSync(process.execPath, [bin, 'doctor'], { cwd, encoding: 'utf8', env: environment })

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
    const store = [
      'Store:',
      `● green  ${join(realpathSync(root), 'storage/baori.db')} (embedded, schema 0 of 6): not created yet; the guard creates it on first start`,
      'Memory:',
      '● embedded: kept across a restart',
      'Knowledge:',
      '○ embedded: searches by words; by meaning is off: the embedded store searches by words ' +
        'only; search by meaning needs the Postgres store with the vector extension',
    ]
    const tools = [
      'Tools, as the guard calls them in a live run:',
      ...[
        'add-comment',
        'get-ticket',
        'list-ticket-comments',
        'search-tickets',
        'update-status',
      ].map((tool) => `● live-callable  zendesk-tickets/${tool} (reaches acme-shop.zendesk.com)`),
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
      '○ grey  carrier (http, not granted): CARRIER_TOKEN not set',
      '  Fix: Set CARRIER_TOKEN in .env or the environment, then run baori doctor again.',
      '● green  drive (fakes, not granted): ready',
      '● green  payments (fakes, granted): ready',
      '● green  shop (fakes, granted): ready',
      '○ grey  slack (slack, not granted): SLACK_BOT_TOKEN not set',
      '  Fix: Set SLACK_BOT_TOKEN in .env or the environment, then run baori doctor again.',
      '○ grey  zendesk (webhook, granted): ZENDESK_WEBHOOK_SECRET not set',
      '  Fix: Set ZENDESK_WEBHOOK_SECRET in .env or the environment, then run baori doctor again.',
      '○ grey  zendesk-tickets (zendesk, granted): ZENDESK_CLIENT_ID not set, ZENDESK_CLIENT_SECRET not set',
      '  Fix: Set ZENDESK_CLIENT_ID and ZENDESK_CLIENT_SECRET in .env or the environment, then run baori doctor again.',
      ...store,
      ...tools,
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
      ...rows.slice(5, 10),
      '● green  zendesk (webhook, granted): ready',
      '● green  zendesk-tickets (zendesk, granted): ready, and baori doctor lists which of its tools a live run calls',
      ...store,
      ...tools,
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
      ['triage', 0],
    ],
  )
  assert.deepEqual(
    built.entryWarnings.map(({ file }) => file),
    ['entries/agents.ts'],
  )
})
