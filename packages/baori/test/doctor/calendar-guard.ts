import assert from 'node:assert/strict'
import { spawn, type ChildProcess } from 'node:child_process'
import { createHash } from 'node:crypto'
import { chmodSync, mkdirSync, mkdtempSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'

import { type SignInGuard, signInGuard } from '../../src/cli/connections/signin-guard.js'
import { addressIn, buildGuard } from '../../src/cli/guard-process.js'
import { environmentWith, setInEnvironment } from '../../src/config.js'
import { route } from '../webhooks/support.js'

/** The operator key of the guard below, which no output of doctor may hold. */
export const OPERATOR_KEY = 'operator-key-planted-in-the-doctor-test'

/** A project whose one connection, a calendar, belongs to the end user, with a real guard on fakes that holds its store. */
export interface CalendarGuard {
  readonly root: string
  readonly url: string
  readonly port: string
  /** Signs a person in on the guard's fakes page, as by opening the printed address. */
  readonly signIn: (actor: string) => Promise<void>
  /** Asks an owner's command of the guard. */
  readonly ask: SignInGuard
  readonly stop: () => Promise<void>
}

const calendar = {
  driver: 'calendar',
  settings: {},
  env: [],
  hosts: ['accounts.example'],
  endUser: true,
  signIn: {
    kind: 'person',
    authorize: 'https://accounts.example/auth',
    token: 'https://accounts.example/token',
    scopes: ['read'],
  },
}

/** A project with the calendar connection and no build: what doctor and the guard read of one. */
export function calendarProject(): string {
  const root = mkdtempSync(join(tmpdir(), 'baori-doctor-url-'))
  mkdirSync(join(root, '.baori/plans'), { recursive: true })
  const step = { id: 'a', kind: 'tool', tool: 'x', access: 'read' }
  const plan = { plan: 1, agent: 'desk', version: '1.0.0', connections: [], steps: [step] }
  const hash = createHash('sha256').update(OPERATOR_KEY).digest('hex')
  const keys = [{ name: 'ops', hash, permissions: ['operator'] }]
  const entries = { entries: 1, routes: [route('calendar', 'CALENDAR_SECRET', ['event.created'])] }
  const files = {
    '.gitignore': 'storage/\n',
    '.baori/connections.json': JSON.stringify({ format: 1, connections: { calendar } }),
    '.baori/entries.json': JSON.stringify(entries),
    '.baori/plans/desk.json': JSON.stringify(plan),
    'keys.json': JSON.stringify({ keys }),
  }
  for (const [file, text] of Object.entries(files)) writeFileSync(join(root, file), text)
  return root
}

const serving = (guard: ChildProcess): Promise<string> =>
  new Promise((resolve, reject) => {
    let said = ''
    guard.stderr?.setEncoding('utf8')
    guard.stderr?.on('data', (chunk: string) => {
      said += chunk
      const address = addressIn(said)
      if (address !== undefined) resolve(`http://${address}`)
    })
    guard.once('exit', () => {
      reject(new Error(`the guard stopped before serving: ${said}`))
    })
  })

async function stopped(child: ChildProcess): Promise<void> {
  if (child.exitCode !== null) return
  const gone = new Promise((resolve) => child.once('exit', resolve))
  child.kill('SIGTERM')
  await gone
}

/** A folder whose go command hands over the guard already built here, as doctor builds the same one for each question. */
function goGiving(binary: string): string {
  const folder = `${binary}-go`
  mkdirSync(folder)
  const go = join(folder, 'go')
  const script = `for word; do [ "$before" = -o ] && cp '${binary}' "$word"; before=$word; done`
  writeFileSync(go, `#!/bin/sh\n${script}\nexit 0\n`)
  chmodSync(go, 0o755)
  return folder
}

const guardFlags = (root: string, port: number): string[] => [
  ...['serve', '--mode', 'fakes', '--addr', `127.0.0.1:${String(port)}`],
  ...[
    '--plans',
    join(root, '.baori/plans'),
    '--connections',
    join(root, '.baori/connections.json'),
  ],
  ...['--store', join(root, 'storage/baori.db'), '--keys', join(root, 'keys.json')],
]

/** Signs a person in on the fakes page of a guard, through the link its owner's command gives. */
async function signInOn(url: string, ask: SignInGuard, actor: string): Promise<void> {
  const link = ask('link', ['--connection', 'calendar', '--actor', actor])
  const { address } = link as { address: string }
  const body = new URLSearchParams({ link: new URL(address).searchParams.get('link') ?? '' })
  const start = await fetch(`${url}/sign-in/start`, {
    method: 'POST',
    body,
    redirect: 'manual',
  })
  const { pathname, search } = new URL(start.headers.get('location') ?? '', url)
  assert.match(await (await fetch(`${url}${pathname}${search}`)).text(), /signed in/iu)
}

/** Starts the guard of a calendar project on the port given, 0 for a free one. */
export async function calendarGuard(port = 0): Promise<CalendarGuard> {
  const root = calendarProject()
  const scratch = join(root, 'guard-bin')
  mkdirSync(scratch)
  const binary = await buildGuard({ scratch })
  const restore = setInEnvironment(
    new Map([
      ['BAORI_MEMORY_KEY', '01'.repeat(32)],
      ['PATH', `${goGiving(binary)}:${process.env.PATH ?? ''}`],
    ]),
  )
  const guard = spawn(binary, guardFlags(root, port), {
    cwd: root,
    env: environmentWith({}),
    stdio: ['ignore', 'ignore', 'pipe'],
  })
  const url = await serving(guard)
  const ask = signInGuard(binary, root, { url, key: OPERATOR_KEY })
  return {
    root,
    url,
    port: new URL(url).port,
    ask,
    signIn: (actor) => signInOn(url, ask, actor),
    stop: async () => {
      await stopped(guard)
      restore()
      rmSync(root, { recursive: true, force: true })
    },
  }
}

/** A server in a process of its own, as doctor stops this one while it asks: it refuses every call and repeats its key. */
export async function repeatingGuard(): Promise<{ url: string; stop: () => Promise<void> }> {
  const source = `const s = require('node:http').createServer((q, a) => {
    a.statusCode = 500
    a.end(JSON.stringify({ error: 'no store for ' + q.headers.authorization }))
  }).listen(0, '127.0.0.1', () => console.error('addr=127.0.0.1:' + s.address().port))`
  const server = spawn(process.execPath, ['-e', source], { stdio: ['ignore', 'ignore', 'pipe'] })
  return { url: await serving(server), stop: () => stopped(server) }
}
