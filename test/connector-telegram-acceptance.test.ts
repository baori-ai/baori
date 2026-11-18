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
  TELEGRAM_BOT_TOKEN: '7000000001:AAplantedTelegramBotToken_c4f1-Q2',
  TELEGRAM_WEBHOOK_SECRET: 'planted_telegram-webhook-secret-9e3a',
}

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
    text.replace('"dependencies": {', '"dependencies": {\n    "@baori/connector-telegram": "*",'),
  )
  edit('config/connections.ts', (text) =>
    text.replace(
      '  slack: {',
      "  telegram: { driver: 'telegram', key: env('TELEGRAM_BOT_TOKEN') },\n  slack: {",
    ),
  )
  edit('entries/agents.ts', (text) =>
    text.replace(
      "entry.webhook('zendesk', Triage).signedWith('zendesk')",
      "entry.webhook('zendesk', Triage).signedWith('zendesk')\nentry.webhook('telegram-chats', Triage).signedWith('telegram').on('message.received')",
    ),
  )
  edit('app/support/agents/triage/agent.yaml', (text) =>
    text.replace(
      "entry: [http, 'webhook:zendesk']",
      "entry: [http, 'webhook:zendesk', webhook:telegram-chats]",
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

void test('AC-24: a connection named telegram compiles to its one host, its token put in the address', () => {
  const { connections } = compiled('connections.json') as {
    connections: Record<
      string,
      { driver: string; hosts: string[]; signIn?: object; server?: string }
    >
  }
  const connection = connections.telegram
  assert.equal(connection?.driver, 'telegram')
  assert.deepEqual(connection.hosts, ['api.telegram.org'])
  assert.deepEqual(connection.signIn, { kind: 'key', path: true, prefix: 'bot' })
  assert.equal(connection.server, 'https://api.telegram.org')
})

void test('AC-20: the route checks the shared secret header and keys each update by its update id', () => {
  const { routes } = compiled('entries.json') as {
    routes: { source?: string; signing?: Record<string, unknown>; events?: { on?: object } }[]
  }
  const route = routes.find(({ source }) => source === 'telegram-chats')
  assert.deepEqual(route?.signing, {
    scheme: 'secret-header',
    connection: 'telegram',
    secret: 'TELEGRAM_WEBHOOK_SECRET',
    tolerance: 300,
    deliveryId: { field: 'update_id' },
    signatureHeader: 'X-Telegram-Bot-Api-Secret-Token',
  })
  assert.deepEqual(Object.keys(route.events?.on ?? {}), ['message.received'])
})

void test('AC-26: no planted bot token or webhook secret appears in compiled output, .baori files or doctor output', () => {
  const text = builtText(root) + printed
  assert.match(text, /"key": ?"TELEGRAM_BOT_TOKEN"/u)
  const lines = Object.entries(planted).map(([name, value]) => `${name}=${value}\n`)
  const doctor = doctorOf(root, lines.join(''))
  assert.match(doctor.text, /green {2}telegram \(telegram, granted\): ready/u)
  for (const value of [...Object.values(planted), 'AAplantedTelegramBotToken']) {
    assert.ok(!text.includes(value), 'a planted value reached the compiled output')
    assert.ok(!doctor.text.includes(value), 'a planted value reached doctor')
  }
})

void test('AC-40: Play answers every Telegram tool from the fake with no key, the send included', async () => {
  setToolTable(compiledTools(root))
  useAnswers(root)
  try {
    const sent = await connectorAnswer('telegram/send-message', {
      chat_id: '1111111',
      text: 'On its way.',
    })
    assert.equal(sent.source, 'fake')
    const read = await connectorAnswer('telegram/get-chat', { chat_id: '@orderhelp' })
    assert.equal(read.source, 'fake')
    for (const value of Object.values(planted))
      assert.ok(!JSON.stringify([read, sent]).includes(value))
  } finally {
    setToolTable(undefined)
  }
  const built = Object.keys(compiledTools(root)?.tools ?? {}).filter((name) =>
    name.startsWith('telegram/'),
  )
  assert.deepEqual(built.sort(), ['telegram/get-chat', 'telegram/send-message'])
})
