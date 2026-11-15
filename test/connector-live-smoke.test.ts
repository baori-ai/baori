import assert from 'node:assert/strict'
import { execFileSync } from 'node:child_process'
import { randomBytes } from 'node:crypto'
import { mkdtempSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { dirname, join } from 'node:path'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'

type Env = Readonly<Record<string, string | undefined>>

interface Smoke {
  readonly driver: string
  readonly tool: string
  readonly keys: readonly string[]
  readonly testMode?: (env: Env) => boolean
  /** The key of a test refresh token the smoke stores sealed through guard store before it calls. */
  readonly signIn?: string
}

/** One read per first-party connector, each in the vendor's test mode or a test workspace of synthetic content. */
const SMOKES: readonly Smoke[] = [
  {
    driver: 'stripe',
    tool: 'stripe/retrieve-customer',
    keys: ['STRIPE_API_KEY'],
    testMode: (env) => (env.STRIPE_API_KEY ?? '').startsWith('sk_test_'),
  },
  { driver: 'slack', tool: 'slack/lookup-channel', keys: ['SLACK_BOT_TOKEN'] },
  {
    driver: 'google-drive',
    tool: 'google-drive/list-files',
    keys: ['GOOGLE_DRIVE_CLIENT_ID', 'GOOGLE_DRIVE_CLIENT_SECRET', 'GOOGLE_DRIVE_REFRESH_TOKEN'],
    signIn: 'GOOGLE_DRIVE_REFRESH_TOKEN',
  },
  { driver: 'notion', tool: 'notion/read-blocks', keys: ['NOTION_TOKEN'] },
  {
    driver: 'sharepoint',
    tool: 'sharepoint/list-changes',
    keys: ['SHAREPOINT_TENANT', 'SHAREPOINT_CLIENT_ID', 'SHAREPOINT_CLIENT_SECRET'],
  },
]

const inputKey = ({ driver }: Smoke): string =>
  `BAORI_SMOKE_${driver.toUpperCase().replace('-', '_')}_INPUT`

/** Why a smoke does not run, or nothing when it runs. It never names a key's value. */
const smokeOff = (smoke: Smoke, env: Env): string | undefined => {
  const needs = ['BAORI_SMOKE_BUILD', ...smoke.keys, inputKey(smoke)]
  const missing = needs.filter((name) => (env[name] ?? '') === '')
  if (env.BAORI_LIVE_SMOKE !== '1')
    return `the ${smoke.driver} smoke is off: set BAORI_LIVE_SMOKE=1`
  if (missing.length > 0) return `the ${smoke.driver} smoke did not run: set ${missing.join(', ')}`
  if (smoke.testMode?.(env) === false)
    return `the ${smoke.driver} smoke did not run: its key is not a test mode key`
  return undefined
}

const runtime = join(dirname(fileURLToPath(import.meta.url)), '..', 'runtime')

void test('AC-45: every vendor smoke is off by default and says what to set', (t) => {
  for (const smoke of SMOKES) {
    assert.match(smokeOff(smoke, {}) ?? '', /set BAORI_LIVE_SMOKE=1$/)
    const keyed = Object.fromEntries(smoke.keys.map((key) => [key, 'x']))
    const opted = { BAORI_LIVE_SMOKE: '1', BAORI_SMOKE_BUILD: '.baori', ...keyed }
    assert.match(smokeOff(smoke, opted) ?? '', new RegExp(`set ${inputKey(smoke)}$`))
    const reason = smokeOff(smoke, process.env)
    if (reason !== undefined) t.diagnostic(reason)
  }
  const [first] = SMOKES
  assert.ok(first !== undefined)
  const stripe = { BAORI_LIVE_SMOKE: '1', BAORI_SMOKE_BUILD: 'b', BAORI_SMOKE_STRIPE_INPUT: '{}' }
  assert.match(smokeOff(first, { ...stripe, STRIPE_API_KEY: 'rk_live_x' }) ?? '', /test mode/)
  assert.equal(smokeOff(first, { ...stripe, STRIPE_API_KEY: 'sk_test_x' }), undefined)
})

/** Stores the test refresh token sealed in a store of its own through guard store, and names that store. */
function keepToken(smoke: Smoke, env: NodeJS.ProcessEnv): string {
  const store = join(mkdtempSync(join(tmpdir(), 'baori-smoke-')), 'storage', 'baori.db')
  const build = env.BAORI_SMOKE_BUILD ?? ''
  execFileSync(
    'go',
    [
      ...['run', './cmd/guard', 'store', 'sign-in', 'keep', '--store', store],
      ...[
        '--store-config',
        join(build, 'none.json'),
        '--connections',
        join(build, 'connections.json'),
      ],
      ...['--connection', smoke.driver, '--token-env', smoke.signIn ?? ''],
    ],
    { cwd: runtime, env, stdio: 'ignore' },
  )
  return store
}

for (const smoke of SMOKES.filter((one) => smokeOff(one, process.env) === undefined)) {
  void test(`AC-45: the ${smoke.driver} smoke makes its one read live through the fence`, () => {
    const env: NodeJS.ProcessEnv = {
      ...process.env,
      BAORI_SMOKE_TOOL: smoke.tool,
      BAORI_SMOKE_INPUT: process.env[inputKey(smoke)],
    }
    if (smoke.signIn !== undefined) {
      env.BAORI_MEMORY_KEY ??= randomBytes(32).toString('hex')
      env.BAORI_SMOKE_STORE = keepToken(smoke, env)
    }
    const args = ['test', '-count=1', '-tags', 'livesmoke', '-run', '^TestLiveSmoke']
    execFileSync('go', [...args, './internal/connector/'], { cwd: runtime, env, stdio: 'inherit' })
  })
}
