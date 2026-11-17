import assert from 'node:assert/strict'
import { spawnSync } from 'node:child_process'
import { readFileSync, rmSync, writeFileSync } from 'node:fs'
import { join } from 'node:path'
import { after, before, test } from 'node:test'

import { connectorAnswer, useAnswers } from '../packages/baori/src/connectors/fakes/answer.js'
import { setToolTable } from '../packages/baori/src/connectors/tool-table.js'
import { compiledTools } from '../packages/baori/src/connectors/tools-file.js'
import { bin, shopCopy } from './cli-harness.js'
import { builtText } from './connectors/zendesk-shop.js'

const planted = {
  MICROSOFT_365_CLIENT_ID: 'planted-microsoft-client-id-41c7',
  MICROSOFT_365_CLIENT_SECRET: 'planted-microsoft-client-secret-9e02',
  TEAMS_APP_PASSWORD: 'planted-teams-bot-password-6b3d',
}

let root = ''
let printed = ''

const edit = (file: string, change: (text: string) => string): void => {
  writeFileSync(join(root, file), change(readFileSync(join(root, file), 'utf8')))
}

before(() => {
  root = shopCopy()
  edit('package.json', (text) =>
    text.replace(
      '"dependencies": {',
      '"dependencies": {\n    "@baori/connector-microsoft-365": "*",',
    ),
  )
  edit('config/connections.ts', (text) =>
    text.replace(
      '  slack: {',
      "  outlook: { driver: 'microsoft-365', clientId: env('MICROSOFT_365_CLIENT_ID'), clientSecret: env('MICROSOFT_365_CLIENT_SECRET') },\n  slack: {",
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

void test('AC-46: the outlook connection compiles to its package with its own client keys and no Teams key', () => {
  const { connections } = JSON.parse(
    readFileSync(join(root, '.baori', 'connections.json'), 'utf8'),
  ) as {
    connections: Record<
      string,
      {
        driver: string
        hosts: string[]
        endUser?: boolean
        env: { key: string }[]
        signIn?: { token: string; grantedScope?: string }
      }
    >
  }
  const connection = connections.outlook
  assert.equal(connection?.driver, 'microsoft-365')
  assert.deepEqual(connection.hosts, ['graph.microsoft.com', 'login.microsoftonline.com'])
  assert.equal(connection.endUser, true)
  assert.deepEqual(
    connection.env.map(({ key }) => key),
    ['MICROSOFT_365_CLIENT_ID', 'MICROSOFT_365_CLIENT_SECRET'],
  )
  assert.equal(connection.signIn?.grantedScope, 'entra')
  assert.match(connection.signIn.token, /^https:\/\/login\.microsoftonline\.com\/common\//u)
})

void test('AC-24: no planted Microsoft or Teams value appears in compiled output or .baori files', () => {
  const text = builtText(root) + printed
  assert.match(text, /"key": ?"MICROSOFT_365_CLIENT_SECRET"/u)
  for (const value of Object.values(planted)) {
    assert.ok(!text.includes(value), 'a planted value reached the compiled output')
  }
})

const playCalls: readonly (readonly [string, object])[] = [
  ['search-messages', { subject: 'Invoice' }],
  ['read-message', { id: 'ann1' }],
  [
    'send-message',
    {
      message: {
        subject: 'Hi',
        body: { content: 'See you.' },
        toRecipients: [{ emailAddress: { address: 'robin@example.com' } }],
      },
    },
  ],
  ['list-events', { startDateTime: '2026-11-16T00:00:00Z', endDateTime: '2026-11-17T00:00:00Z' }],
  [
    'create-event',
    {
      subject: 'Supplier call',
      start: { dateTime: '2026-11-16T09:00:00', timeZone: 'UTC' },
      end: { dateTime: '2026-11-16T10:00:00', timeZone: 'UTC' },
    },
  ],
]

void test('AC-40: Play answers every Microsoft 365 tool from the fake with no key', async () => {
  setToolTable(compiledTools(root))
  useAnswers(root)
  try {
    for (const [tool, input] of playCalls) {
      const answer = await connectorAnswer(`outlook/${tool}`, input, 'ann')
      assert.equal(answer.source, 'fake', tool)
      assert.ok(!JSON.stringify(answer.output).includes(planted.MICROSOFT_365_CLIENT_SECRET), tool)
    }
  } finally {
    setToolTable(undefined)
  }
  const built = Object.keys(compiledTools(root)?.tools ?? {}).filter((name) =>
    name.startsWith('outlook/'),
  )
  assert.deepEqual(built.sort(), playCalls.map(([tool]) => `outlook/${tool}`).sort())
})
