import assert from 'node:assert/strict'
import { spawnSync } from 'node:child_process'
import { existsSync, mkdtempSync, readdirSync, readFileSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join, resolve } from 'node:path'
import { test } from 'node:test'

const ROOT = resolve(import.meta.dirname, '..')
const SCRIPT = join(ROOT, 'scripts', 'live-check.mjs')

const KEY = 'fake-anthropic-livecheck-secret-value'
const URL_TEXT = 'postgres://owner:pg-pass-9137@db.example.internal:5544/baori'
const MEMORY_KEY = 'memory-key-livecheck-8812'
const OPENAI = 'fake-openai-livecheck-4471'
const PAIRS =
  'host=kv-host.example.internal port=5544 user=kv-owner password=kv-pass-5521 dbname=baori'

const FAKE = `import { writeFileSync } from 'node:fs'
import { test } from 'node:test'
writeFileSync(process.env.LIVE_CHECK_MARK, 'ran')
test('AC-16, 8.1 check 5: fake', (t) => {
  t.diagnostic('AC-16 cost 0.0123')
  console.log('key', process.env.ANTHROPIC_API_KEY, 'url', process.env.BAORI_STORE_POSTGRES_URL)
})
test('AC-17, 8.2 check 6: fake', (t) => {
  t.diagnostic('AC-17 cost 0.002')
  const store = process.env.BAORI_STORE_POSTGRES_URL
  const url = URL.canParse(store) ? new URL(store) : undefined
  const host = url?.hostname ?? /host=(\\S+)/.exec(store)?.[1]
  const pass = url?.password ?? /password=(\\S+)/.exec(store)?.[1]
  console.error('getaddrinfo ENOTFOUND ' + host)
  throw new Error('failed with ' + process.env.OPENAI_API_KEY + ' at ' + store + ' pass ' + pass + ' ' + process.env.BAORI_MEMORY_KEY)
})
`

interface Run {
  readonly status: number | null
  readonly out: string
  readonly ran: boolean
  readonly dir: string
}

function run(env: Readonly<Record<string, string>>): Run {
  const dir = mkdtempSync(join(tmpdir(), 'live-check-'))
  const fake = join(dir, 'fake.test.mjs')
  const mark = join(dir, 'ran.txt')
  writeFileSync(fake, FAKE)
  const done = spawnSync(process.execPath, [SCRIPT, fake], {
    cwd: ROOT,
    encoding: 'utf8',
    env: { PATH: process.env.PATH ?? '', HOME: dir, TMPDIR: dir, LIVE_CHECK_MARK: mark, ...env },
  })
  return { status: done.status, out: `${done.stdout}${done.stderr}`, ran: existsSync(mark), dir }
}

const everyFile = (dir: string): string =>
  readdirSync(dir, { recursive: true, withFileTypes: true })
    .filter((entry) => entry.isFile())
    .map((entry) => readFileSync(join(entry.parentPath, entry.name), 'utf8'))
    .join('\n')

void test('AC-38: live:check names the missing key or Postgres address and stops before any call', () => {
  const full = {
    ANTHROPIC_API_KEY: KEY,
    BAORI_STORE_POSTGRES_URL: URL_TEXT,
    BAORI_MEMORY_KEY: MEMORY_KEY,
  }
  for (const name of Object.keys(full)) {
    const { status, out, ran } = run({ ...full, [name]: '' })
    assert.equal(status, 2, out)
    assert.match(out, new RegExp(`set ${name}`))
    assert.equal(ran, false, 'the live tests ran with a variable missing')
  }
  const none = run({})
  assert.equal(none.status, 2)
  assert.match(none.out, /set ANTHROPIC_API_KEY, BAORI_STORE_POSTGRES_URL, BAORI_MEMORY_KEY/)
  assert.equal(none.ran, false)
})

void test('AC-39: live:check never prints, logs or writes the key or the Postgres address', () => {
  const { status, out, ran, dir } = run({
    ANTHROPIC_API_KEY: KEY,
    BAORI_STORE_POSTGRES_URL: URL_TEXT,
    BAORI_MEMORY_KEY: MEMORY_KEY,
    OPENAI_API_KEY: OPENAI,
  })
  assert.equal(ran, true)
  assert.equal(status, 1, out)
  assert.match(out, /AC-16 8\.1 check 5[^\n]*: pass, cost 0\.0123/)
  assert.match(out, /AC-17 8\.2 check 6[^\n]*: fail, cost 0\.002/)
  assert.match(out, /AC-18 8\.2 check 7[^\n]*: skipped, set GOOGLE_DRIVE_CLIENT_ID/)
  assert.match(out, /total cost 0\.0143/)
  assert.match(out, /\[hidden\]/)
  const written = everyFile(dir)
  for (const secret of [KEY, URL_TEXT, MEMORY_KEY, OPENAI, 'pg-pass-9137', 'db.example.internal']) {
    assert.equal(out.includes(secret), false, `printed ${secret.slice(0, 6)}`)
    assert.equal(written.includes(secret), false, `wrote ${secret.slice(0, 6)}`)
  }
})

void test('AC-39: live:check hides the Postgres host name and a key=value password, errors included', () => {
  for (const [store, host, pass] of [
    [URL_TEXT, 'db.example.internal', 'pg-pass-9137'],
    [PAIRS, 'kv-host.example.internal', 'kv-pass-5521'],
  ] as const) {
    const { status, out, dir } = run({
      ANTHROPIC_API_KEY: KEY,
      BAORI_STORE_POSTGRES_URL: store,
      BAORI_MEMORY_KEY: MEMORY_KEY,
    })
    assert.equal(status, 1, out)
    assert.match(out, /getaddrinfo ENOTFOUND \[hidden\]/)
    for (const secret of [host, pass]) {
      assert.equal(out.includes(secret), false, `printed ${secret.slice(0, 6)}`)
      assert.equal(everyFile(dir).includes(secret), false, `wrote ${secret.slice(0, 6)}`)
    }
  }
})

void test('AC-38: npm test and the pre-push hook never run live:check', () => {
  const { scripts } = JSON.parse(readFileSync(join(ROOT, 'package.json'), 'utf8')) as {
    scripts: Record<string, string>
  }
  assert.equal(scripts['live:check'], 'node scripts/live-check.mjs')
  const reached = Object.entries(scripts).filter(([name]) => name !== 'live:check')
  for (const [name, command] of reached) assert.doesNotMatch(command, /live:check|live-check/, name)
  for (const hook of ['lefthook.yml', '.githooks/pre-push', '.githooks/lefthook-run'])
    assert.doesNotMatch(readFileSync(join(ROOT, hook), 'utf8'), /live:check|live-check/, hook)
})
