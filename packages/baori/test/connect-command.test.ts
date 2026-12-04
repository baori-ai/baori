import assert from 'node:assert/strict'
import { chmodSync, mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { test } from 'node:test'

import {
  connectCommand,
  connectFlagsOf,
  type ConnectSeams,
} from '../src/cli/connections/connect-command.js'
import { signInArgs, signInGuard } from '../src/cli/connections/signin-guard.js'
import { guardSignIns, signInRows } from '../src/cli/doctor/doctor-signins.js'
import { buildGuard } from '../src/cli/guard-process.js'

const person = {
  kind: 'person',
  authorize: 'https://accounts.example/auth',
  token: 'https://accounts.example/token',
  scopes: ['read'],
}
const connection = (endUser: boolean): object => ({
  driver: 'calendar',
  settings: {},
  env: [],
  hosts: ['accounts.example'],
  signIn: person,
  ...(endUser && { endUser }),
})

function project(): string {
  const root = mkdtempSync(join(tmpdir(), 'baori-connect-'))
  mkdirSync(join(root, '.baori'))
  const connections = { calendar: connection(true), drive: connection(false) }
  writeFileSync(join(root, '.baori/connections.json'), JSON.stringify({ format: 1, connections }))
  return root
}

const io = (cwd: string) => {
  const out: string[] = []
  const err: string[] = []
  return { io: { cwd, out: (l: string) => out.push(l), err: (l: string) => err.push(l) }, out, err }
}

const faked = (states: readonly string[]): ConnectSeams => {
  let look = 0
  return {
    wait: () => Promise.resolve(),
    guard: () =>
      Promise.resolve({
        ask: (verb: string) =>
          verb === 'link'
            ? { address: 'https://g/sign-in/start?link=x', redirect: 'https://g/sign-in/back' }
            : { state: states[look++] ?? 'needs-sign-in' },
        done: () => undefined,
      }),
  }
}

void test('AC-50: baori connect prints the sign-in address first, waits and names the connection', async () => {
  const shown = io('/p')
  const code = await connectCommand(
    { connection: 'drive' },
    shown.io,
    faked(['needs-sign-in', 'signed-in']),
  )
  assert.equal(code, 0)
  assert.deepEqual(shown.out, [
    'Open this address to sign in to drive: https://g/sign-in/start?link=x',
    'The redirect address to register with the tool is https://g/sign-in/back',
    'Signed in to drive.',
  ])
  const late = io('/p')
  assert.equal(await connectCommand({ connection: 'drive' }, late.io, faked([])), 1)
  assert.match(
    late.err[0] ?? '',
    /did not complete: this sign-in link has expired or was already used/u,
  )
})

void test('AC-50: connect takes one connection, a person and a console address', () => {
  assert.deepEqual(connectFlagsOf(['cal', '--as', 'ann', '--console', 'https://g']), {
    connection: 'cal',
    actor: 'ann',
    console: 'https://g',
  })
  assert.deepEqual(connectFlagsOf(['cal']), { connection: 'cal' })
  assert.throws(() => connectFlagsOf([]), /Name one connection/u)
  assert.throws(() => connectFlagsOf(['a', 'b']), /Name one connection/u)
})

void test('AC-48, AC-49, AC-68: doctor shows each sign-in on one line, a count for end users and a moved redirect', () => {
  const rows = signInRows({
    redirect: 'https://g/sign-in/back',
    connections: [
      { connection: 'cal', state: 'people', people: 3 },
      { connection: 'drive', state: 'signed-in', expires: '2026-11-14T10:00:00Z' },
      {
        connection: 'docs',
        state: 'expiring',
        expires: '2026-11-14T09:00:00Z',
        redirectMismatch: true,
      },
      { connection: 'mail', state: 'needs-sign-in', address: 'https://g/sign-in/start?link=y' },
    ],
  })
  assert.equal(rows[1], '  Redirect address to register with each tool: https://g/sign-in/back')
  assert.equal(rows[2], '● cal: 3 people signed in')
  assert.match(rows[3] ?? '', /^● drive: signed in/u)
  assert.match(rows[4] ?? '', /^● docs: expiring at 2026-11-14T09:00:00Z/u)
  assert.match(rows[5] ?? '', /another redirect address; register https:\/\/g\/sign-in\/back/u)
  assert.match(rows[6] ?? '', /^○ mail: needs sign-in, open https:\/\/g\/sign-in\/start\?link=y/u)
  assert.deepEqual(signInRows({ redirect: 'r', connections: [] }), [])
})

void test('the sign-in guard passes the store and connections and reads one JSON line or the first refusal', () => {
  const folder = mkdtempSync(join(tmpdir(), 'baori-fake-guard-'))
  try {
    const binary = join(folder, 'guard')
    writeFileSync(
      binary,
      '#!/bin/sh\nif [ "$3" = "counts" ]; then echo \'{"counts":[]}\'; exit 0; fi\n' +
        'if [ "$3" = "quiet" ]; then exit 3; fi\necho "refused here" >&2\necho "more" >&2\nexit 1\n',
    )
    chmodSync(binary, 0o700)
    const ask = signInGuard(binary, folder)
    assert.deepEqual(ask('counts', []), { counts: [] })
    assert.throws(() => ask('link', []), /^Error: refused here$/u)
    assert.throws(() => ask('quiet', []), /stopped with status 3/u)
    assert.deepEqual(signInArgs('/p', 'list', ['--limit', '2']).slice(0, 4), [
      'store',
      'sign-in',
      'list',
      '--store',
    ])
  } finally {
    rmSync(folder, { recursive: true, force: true })
  }
})

void test('AC-50, AC-48: on a real guard connect waits for the sign-in and doctor reads the states', async () => {
  const root = project()
  process.env.BAORI_MEMORY_KEY = '01'.repeat(32)
  process.env.CONNECT_TEST_TOKEN = 'canary-refresh-connect'
  try {
    const line = await guardSignIns(root)
    assert.deepEqual(
      line?.connections.map(({ connection: name, state }) => [name, state]),
      [
        ['calendar', 'people'],
        ['drive', 'needs-sign-in'],
      ],
    )
    const shown = io(root)
    const ask = signInGuard(await buildGuard({ scratch: root }), root)
    const code = await connectCommand({ connection: 'drive', console: 'https://g' }, shown.io, {
      wait: () =>
        Promise.resolve(
          ask('keep', ['--connection', 'drive', '--token-env', 'CONNECT_TEST_TOKEN']),
        ),
    })
    assert.equal(code, 0, shown.err.join('\n'))
    assert.match(
      shown.out[0] ?? '',
      /^Open this address to sign in to drive: https:\/\/g\/sign-in\/start\?link=/u,
    )
    assert.equal(shown.out.at(-1), 'Signed in to drive.')
  } finally {
    Reflect.deleteProperty(process.env, 'BAORI_MEMORY_KEY')
    Reflect.deleteProperty(process.env, 'CONNECT_TEST_TOKEN')
    rmSync(root, { recursive: true, force: true })
  }
  assert.equal(await guardSignIns(mkdtempSync(join(tmpdir(), 'baori-empty-'))), undefined)
})

void test('AC-7, AC-50: connect hands a running guard address and operator key to the guard binary, the key by its environment', async () => {
  assert.deepEqual(connectFlagsOf(['cal', '--url', 'http://127.0.0.1:4400', '--key', 'k']), {
    connection: 'cal',
    url: 'http://127.0.0.1:4400',
    key: 'k',
  })
  const handed: unknown[] = []
  const seams = faked(['signed-in'])
  const shown = io('/p')
  const flags = { connection: 'drive', url: 'http://127.0.0.1:4400', key: 'k' }
  const guard: ConnectSeams['guard'] = (root, running) => {
    handed.push(running)
    return seams.guard?.(root, running) ?? Promise.reject(new Error('no guard'))
  }
  assert.equal(await connectCommand(flags, shown.io, { ...seams, guard }), 0)
  assert.deepEqual(handed, [{ url: 'http://127.0.0.1:4400', key: 'k' }])
  const folder = mkdtempSync(join(tmpdir(), 'baori-running-guard-'))
  try {
    const binary = join(folder, 'guard')
    writeFileSync(
      binary,
      '#!/bin/sh\necho "{\\"args\\":\\"$*\\",\\"key\\":\\"$BAORI_SIGN_IN_KEY\\"}"\n',
    )
    chmodSync(binary, 0o700)
    const asked = signInGuard(binary, folder, { url: 'http://g', key: 'op' })('list', []) as {
      args: string
      key: string
    }
    assert.match(asked.args, /--url http:\/\/g --key-env BAORI_SIGN_IN_KEY$/u)
    assert.equal(asked.key, 'op')
    assert.doesNotMatch(asked.args, /\bop\b/u)
  } finally {
    rmSync(folder, { recursive: true, force: true })
  }
})

void test('RL-0671: doctor asks a running guard for sign-ins with no address or operator key and shows one grey not-read row when it refuses', async () => {
  const root = project()
  try {
    const binary = join(root, 'guard')
    writeFileSync(
      binary,
      '#!/bin/sh\nprintf "%s|%s" "$*" "$BAORI_SIGN_IN_KEY" > "$(dirname "$0")/asked"\n' +
        'echo "the guard refused: this route needs an operator key" >&2\nexit 1\n',
    )
    chmodSync(binary, 0o700)
    assert.deepEqual(await guardSignIns(root, () => Promise.resolve(binary)), {
      redirect: '',
      connections: [],
      unread: 'the guard refused: this route needs an operator key',
    })
    const [args = '', key] = readFileSync(join(root, 'asked'), 'utf8').split('|')
    assert.match(args, /^store sign-in states /u)
    assert.doesNotMatch(args, /--url|--key-env/u)
    assert.equal(key, '')
  } finally {
    rmSync(root, { recursive: true, force: true })
  }
})
