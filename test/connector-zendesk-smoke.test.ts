import assert from 'node:assert/strict'
import { execFileSync, spawnSync } from 'node:child_process'
import { randomBytes } from 'node:crypto'
import { mkdirSync, mkdtempSync, symlinkSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { test } from 'node:test'

import { bin, repo } from './cli-harness.js'

type Env = Readonly<Record<string, string | undefined>>

const runtime = join(repo, 'runtime')
const needs = [
  'ZENDESK_SITE',
  'ZENDESK_CLIENT_ID',
  'ZENDESK_CLIENT_SECRET',
  'ZENDESK_REFRESH_TOKEN',
  'BAORI_SMOKE_ZENDESK_TICKET',
]

/** Why the Zendesk smoke does not run, or nothing when it runs. It never names a value. */
export function zendeskSmokeOff(env: Env): string | undefined {
  if (env.BAORI_LIVE_SMOKE !== '1') return 'the Zendesk smoke is off: set BAORI_LIVE_SMOKE=1'
  const missing = needs.filter((name) => (env[name] ?? '') === '')
  return missing.length > 0 ? `the Zendesk smoke did not run: set ${missing.join(', ')}` : undefined
}

void test('AC-37: the Zendesk smoke is skipped with its env absent, and says what to set', (t) => {
  assert.match(zendeskSmokeOff({}) ?? '', /set BAORI_LIVE_SMOKE=1$/u)
  assert.match(zendeskSmokeOff({ BAORI_LIVE_SMOKE: '1' }) ?? '', /set ZENDESK_SITE, /u)
  const all = Object.fromEntries(needs.map((name) => [name, 'x']))
  assert.equal(zendeskSmokeOff({ BAORI_LIVE_SMOKE: '1', ...all }), undefined)
  const reason = zendeskSmokeOff(process.env)
  if (reason !== undefined) t.diagnostic(reason)
})

/** A project of one zendesk-tickets connection on the site the owner names, built with baori build. */
function smokeProject(site: string): string {
  const root = mkdtempSync(join(tmpdir(), 'baori-zendesk-'))
  const dependencies = { baori: '*', '@baori/connector-zendesk': '*' }
  writeFileSync(join(root, 'package.json'), JSON.stringify({ name: 'smoke', dependencies }))
  mkdirSync(join(root, 'node_modules', '@baori'), { recursive: true })
  symlinkSync(join(repo, 'packages/baori'), join(root, 'node_modules/baori'))
  const pack = join(repo, 'packages/connector-zendesk')
  symlinkSync(pack, join(root, 'node_modules/@baori/connector-zendesk'))
  mkdirSync(join(root, 'config'))
  const connection = `{ driver: 'zendesk', site: ${JSON.stringify(site)}, clientId: env('ZENDESK_CLIENT_ID'), clientSecret: env('ZENDESK_CLIENT_SECRET') }`
  writeFileSync(
    join(root, 'config/connections.ts'),
    `import { defineConnections, env } from 'baori'\n\nexport const connections = defineConnections({ 'zendesk-tickets': ${connection} })\n`,
  )
  const built = spawnSync(process.execPath, [bin, 'build'], { cwd: root, encoding: 'utf8' })
  assert.equal(built.status, 0, 'baori build of the smoke project failed')
  return join(root, '.baori')
}

if (zendeskSmokeOff(process.env) === undefined)
  void test('AC-37: the Zendesk smoke reads one ticket and searches once, naming no value', () => {
    const build = smokeProject(process.env.ZENDESK_SITE ?? '')
    const env: NodeJS.ProcessEnv = { ...process.env }
    env.BAORI_MEMORY_KEY ??= randomBytes(32).toString('hex')
    const store = join(mkdtempSync(join(tmpdir(), 'baori-zendesk-store-')), 'baori.db')
    const files = [
      '--store-config',
      join(build, 'none.json'),
      '--connections',
      join(build, 'connections.json'),
    ]
    const keep = [
      '--connection',
      'zendesk-tickets',
      '--actor',
      'ann',
      '--token-env',
      'ZENDESK_REFRESH_TOKEN',
    ]
    execFileSync(
      'go',
      ['run', './cmd/guard', 'store', 'sign-in', 'keep', '--store', store, ...files, ...keep],
      {
        cwd: runtime,
        env,
        stdio: 'ignore',
      },
    )
    const ticket = Number(process.env.BAORI_SMOKE_ZENDESK_TICKET)
    for (const [tool, input] of [
      ['zendesk-tickets/get-ticket', { ticket_id: ticket }],
      ['zendesk-tickets/search-tickets', { status: 'open' }],
    ] as const) {
      const smoke = {
        ...env,
        BAORI_SMOKE_BUILD: build,
        BAORI_SMOKE_STORE: store,
        BAORI_SMOKE_TOOL: tool,
        BAORI_SMOKE_INPUT: JSON.stringify(input),
        BAORI_SMOKE_ACTOR: 'ann',
      }
      const args = [
        'test',
        '-count=1',
        '-tags',
        'livesmoke',
        '-run',
        '^TestLiveSmoke',
        './internal/connector/',
      ]
      execFileSync('go', args, { cwd: runtime, env: smoke, stdio: 'ignore' })
    }
  })
