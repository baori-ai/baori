import assert from 'node:assert/strict'
import { spawn, spawnSync, type ChildProcess } from 'node:child_process'
import { createHash } from 'node:crypto'
import { cpSync, mkdirSync, mkdtempSync, rmSync, symlinkSync, writeFileSync } from 'node:fs'
import { join } from 'node:path'
import { after, before, test } from 'node:test'

import { addressIn, buildGuard } from '../packages/baori/dist/cli/guard-process.js'
import { bin, repo } from './cli-harness.js'
import { framework, type RunningWorker } from './worker-harness.js'

const fixture = join(repo, 'examples/acme-shop/tests/support/fixtures/calendar')
const root = mkdtempSync(join(repo, 'examples', 'tmp-calendar-'))
const store = join(root, 'storage', 'baori.db')
const people = { ann: 'ann-key-value', bob: 'bob-key-value' } as const
const memoryKey = { BAORI_MEMORY_KEY: Buffer.alloc(32, 7).toString('base64') }
let guardBinary = ''
let guard: ChildProcess | undefined
let worker: RunningWorker | undefined
let url = ''

const hash = (value: string): string => createHash('sha256').update(value).digest('hex')

function project(): void {
  cpSync(fixture, root, {
    recursive: true,
    filter: (from) => !/\/(\.baori|node_modules)(\/|$)/u.test(from),
  })
  mkdirSync(join(root, 'node_modules/@acme-shop'), { recursive: true })
  symlinkSync('../../connector', join(root, 'node_modules/@acme-shop/baori-connector-calendar'))
  const built = spawnSync(process.execPath, [bin, 'build'], { cwd: root, encoding: 'utf8' })
  assert.equal(built.status, 0, built.stderr)
  const keys = Object.entries(people).map(([name, value]) => ({
    name,
    hash: hash(value),
    permissions: ['operator'],
  }))
  writeFileSync(join(root, 'keys.json'), JSON.stringify({ keys }))
  const route = { kind: 'http', address: '/t/calendar', agent: 'calendar', file: 'entries/t.ts' }
  const routes = [{ ...route, auth: { kind: 'api-key' }, public: false }]
  writeFileSync(join(root, 'routes.json'), JSON.stringify({ entries: 1, routes }))
}

function serving(child: ChildProcess): Promise<string> {
  return new Promise((resolve, reject) => {
    let said = ''
    child.stderr?.setEncoding('utf8')
    child.stderr?.on('data', (chunk: string) => {
      said += chunk
      const address = addressIn(said)
      if (address !== undefined) resolve(`http://${address}`)
    })
    child.once('exit', () => {
      reject(new Error(`the guard stopped before serving: ${said}`))
    })
  })
}

before(async () => {
  project()
  const { compileAgent, startWorker } = await framework()
  worker = await startWorker({
    root,
    plan: await compileAgent({ root, agent: 'calendar' }),
    port: 0,
  })
  const scratch = join(root, 'guard-bin')
  mkdirSync(scratch)
  guardBinary = join(scratch, 'guard')
  await buildGuard({ scratch })
  const places = ['--plans', join(root, '.baori/plans'), '--entries', join(root, 'routes.json')]
  const args = [
    'serve',
    '--mode',
    'fakes',
    '--addr',
    '127.0.0.1:0',
    '--keys',
    join(root, 'keys.json'),
  ]
  guard = spawn(guardBinary, [...args, ...places, '--store', store, '--worker', worker.url], {
    cwd: root,
    env: { ...process.env, ...memoryKey },
    stdio: ['ignore', 'ignore', 'pipe'],
  })
  url = await serving(guard)
})

after(async () => {
  if (guard?.exitCode === null) {
    const stopped = new Promise((resolve) => guard?.once('exit', resolve))
    guard.kill('SIGTERM')
    await stopped
  }
  await worker?.stop()
  rmSync(root, { recursive: true, force: true })
})

/** The guard binary's owner's command on the running guard, with a person's operator key. */
function owner(verb: string, key: string, extra: readonly string[]): Record<string, unknown> {
  const places = ['--store', store, '--connections', join(root, '.baori/connections.json')]
  const reach = ['--url', url, '--key-env', 'TEST_OWNER_KEY']
  const ran = spawnSync(guardBinary, ['store', 'sign-in', verb, ...places, ...reach, ...extra], {
    cwd: root,
    env: { ...process.env, ...memoryKey, TEST_OWNER_KEY: key },
    encoding: 'utf8',
  })
  assert.equal(ran.status, 0, ran.stderr)
  return JSON.parse(ran.stdout) as Record<string, unknown>
}

/** Waits for the line baori connect prints the sign-in address on, and gives the link in it. */
function addressFrom(child: ChildProcess): Promise<string> {
  return new Promise((resolve, reject) => {
    let said = ''
    child.stdout?.setEncoding('utf8')
    child.stdout?.on('data', (chunk: string) => {
      said += chunk
      const found = /sign in to calendar: (\S+)/u.exec(said)?.[1]
      if (found !== undefined) resolve(new URL(found).searchParams.get('link') ?? '')
    })
    child.once('exit', (code) => {
      reject(new Error(`baori connect stopped with ${String(code)} before an address: ${said}`))
    })
  })
}

/** Runs baori connect for a person while the guard holds the store, and signs them in on its fakes page. */
async function connect(actor: keyof typeof people): Promise<void> {
  const args = [bin, 'connect', 'calendar', '--as', actor, '--url', url, '--key', people[actor]]
  const child = spawn(process.execPath, args, { cwd: root, stdio: ['ignore', 'pipe', 'pipe'] })
  const exited = new Promise<number | null>((resolve) => child.once('exit', resolve))
  const link = await addressFrom(child)
  const start = await fetch(`${url}/sign-in/start`, {
    method: 'POST',
    body: new URLSearchParams({ link }),
    redirect: 'manual',
  })
  const location = new URL(start.headers.get('location') ?? '', url)
  const back = await fetch(`${url}${location.pathname}${location.search}`)
  assert.match(await back.text(), /signed in/iu)
  assert.equal(await exited, 0)
}

/** Runs the calendar agent with a person's own key and gives the events it read. */
async function readAs(key: string): Promise<string[]> {
  const authorization = `Bearer ${key}`
  const started = await fetch(`${url}/api/runs`, {
    method: 'POST',
    headers: { authorization, 'content-type': 'application/json' },
    body: JSON.stringify({ agent: 'calendar', input: {} }),
  })
  const { runId } = (await started.json()) as { runId: string }
  const stream = await fetch(`${url}/api/runs/${runId}/events`, {
    headers: { authorization },
    signal: AbortSignal.timeout(60_000),
  })
  const text = await stream.text()
  assert.match(text, /RUN_FINISHED/u)
  const read = (await (
    await fetch(`${url}/api/runs/${runId}`, { headers: { authorization } })
  ).json()) as { steps: { output: { items: { summary: string }[] } }[] }
  return read.steps[0]?.output.items.map((event) => event.summary) ?? []
}

void test('AC-8: two end users signed in on fakes run the demo through the guard and each sees only their own calendar', async () => {
  await connect('ann')
  await connect('bob')
  assert.deepEqual(await readAs(people.ann), ['Ann: supplier call'])
  assert.deepEqual(await readAs(people.bob), ['Bob: stock count', 'Bob: returns review'])
})

void test('AC-7: the owner withdraws a sign-in through the running guard that holds the store', () => {
  const gone = owner('withdraw', people.ann, ['--connection', 'calendar', '--actor', 'bob'])
  assert.deepEqual(gone, { actor: 'bob', revoke: 'none', withdrawn: true })
  const listed = owner('list', people.ann, ['--connection', 'calendar'])
  assert.deepEqual(listed, { people: [{ actor: 'ann', state: 'signed-in' }] })
})
