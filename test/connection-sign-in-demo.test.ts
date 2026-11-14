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
const links: Record<string, string> = {}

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
  for (const actor of Object.keys(people)) links[actor] = linkFor(actor)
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

/** Mints a person's sign-in link as the owner does, before the guard holds the store. */
function linkFor(actor: string): string {
  const places = ['--store', store, '--connections', join(root, '.baori/connections.json')]
  const args = ['store', 'sign-in', 'link', ...places, '--connection', 'calendar', '--actor', actor]
  const ran = spawnSync(guardBinary, args, {
    cwd: root,
    env: { ...process.env, ...memoryKey },
    encoding: 'utf8',
  })
  assert.equal(ran.status, 0, ran.stderr)
  const { address } = JSON.parse(ran.stdout) as { address: string }
  return new URL(address).searchParams.get('link') ?? ''
}

/** Signs a person in on the guard's own fakes page, from the link the owner minted for them. */
async function signIn(actor: string): Promise<void> {
  const start = await fetch(`${url}/sign-in/start`, {
    method: 'POST',
    body: new URLSearchParams({ link: links[actor] ?? '' }),
    redirect: 'manual',
  })
  const location = new URL(start.headers.get('location') ?? '', url)
  const back = await fetch(`${url}${location.pathname}${location.search}`)
  assert.match(await back.text(), /signed in/iu)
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
  await signIn('ann')
  await signIn('bob')
  assert.deepEqual(await readAs(people.ann), ['Ann: supplier call'])
  assert.deepEqual(await readAs(people.bob), ['Bob: stock count', 'Bob: returns review'])
})
