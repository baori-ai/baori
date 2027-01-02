import assert from 'node:assert/strict'
import { after, before, test } from 'node:test'

import { main } from '../src/cli/main.js'
import { setInEnvironment } from '../src/config.js'
import { keep } from './cli-support.js'
import {
  type CalendarGuard,
  calendarGuard,
  OPERATOR_KEY,
  repeatingGuard,
} from './doctor/calendar-guard.js'

/** An address where nothing answers. */
const NOBODY = 'http://127.0.0.1:1'
const USER = 'ann-in-the-address'
const PASSWORD = 'password-in-the-address'
const withUser = (url: string): string => url.replace('//', `//${USER}:${PASSWORD}@`)

const ONE_PERSON = /^● calendar: 1 person signed in$/mu
const ADVICE =
  /does not answer at http:\/\/127\.0\.0\.1:4317; run (baori doctor --url http:\/\/127\.0\.0\.1:<port>) with the address baori dev printed$/mu

let guard: CalendarGuard

before(async () => {
  guard = await calendarGuard()
  await guard.signIn('ann')
})

after(() => guard.stop())

/** What baori doctor prints in the project, on both streams, with BAORI_GUARD_URL set as given. */
async function doctor(args: readonly string[], variable = '', root = guard.root): Promise<string> {
  const restore = setInEnvironment(new Map([['BAORI_GUARD_URL', variable]]))
  const io = keep(root)
  try {
    await main(['doctor', ...args], io)
  } finally {
    restore()
  }
  return [...io.lines, ...io.errors].join('\n')
}

/** The rest of the report, which a guard that gives no sign-ins never takes away. */
const assertReported = (said: string): void => {
  assert.match(said, /^Connections, judged for live mode:/mu)
  assert.match(said, /^Store:$/mu)
}

void test('AC-57: the advice doctor prints, copied with only the port filled in, shows the sign-in of a guard on another port', async () => {
  const first = await doctor([])
  const command = ADVICE.exec(first)?.[1]
  assert.ok(command !== undefined, first)
  const [program, ...args] = command.replace('<port>', guard.port).split(' ')
  assert.equal(program, 'baori')
  assert.match(await doctor(args.slice(1)), ONE_PERSON)
})

void test('AC-58: --url, BAORI_GUARD_URL, and --url over a wrong BAORI_GUARD_URL each show the sign-in', async () => {
  assert.match(await doctor(['--url', guard.url]), ONE_PERSON)
  assert.match(await doctor([], guard.url), ONE_PERSON)
  assert.match(await doctor(['--url', guard.url], NOBODY), ONE_PERSON)
  assert.match(await doctor(['--url', guard.url, '--key', OPERATOR_KEY]), ONE_PERSON)
})

void test('AC-59: with neither flag nor variable doctor asks the guard on port 4317', async () => {
  const usual = await calendarGuard(4317)
  try {
    await usual.signIn('bob')
    assert.match(await doctor([], '', usual.root), ONE_PERSON)
  } finally {
    await usual.stop()
  }
})

void test('AC-60: no output of doctor holds the key, or a user or password of an address', async () => {
  const repeating = await repeatingGuard()
  const key = ['--key', OPERATOR_KEY]
  const console = ['--console', withUser('https://guard.example')]
  const said = {
    table: await doctor(['--url', withUser(guard.url), ...key, ...console]),
    json: await doctor(['--json', '--url', withUser(guard.url), ...key, ...console]),
    mistyped: await doctor(['--ulr', withUser(guard.url), '--kye', OPERATOR_KEY]),
    stray: await doctor([OPERATOR_KEY]),
    silent: await doctor(['--url', withUser(NOBODY), ...key]),
    unreadable: await doctor(['--url', withUser('http://127.0.0.1:port'), ...key]),
    repeated: await doctor(['--url', withUser(repeating.url), ...key]),
  }
  await repeating.stop()
  assert.match(said.table, /1 person signed in/u)
  assert.match(said.table, /https:\/\/guard\.example\/webhooks\/calendar/u)
  assert.match(said.json, /"people":1.*"publicAddress":"https:\/\/guard\.example"/u)
  assert.match(said.mistyped, /baori doctor has no flag --ulr/u)
  assert.match(said.stray, /baori doctor takes no value without its flag/u)
  assert.match(said.silent, /does not answer at http:\/\/127\.0\.0\.1:1; check the address/u)
  assert.match(said.unreadable, /cannot be read/u)
  assert.match(said.repeated, /no store for Bearer \(the key\)/u)
  for (const [which, text] of Object.entries(said))
    for (const secret of [OPERATOR_KEY, USER, PASSWORD])
      assert.ok(!text.includes(secret), `${which} holds ${secret}`)
})

void test('AC-61: a given address where nothing answers is named to check, and a refused key says how to give one, with the report whole', async () => {
  const silent = await doctor(['--url', NOBODY])
  assert.match(silent, /does not answer at http:\/\/127\.0\.0\.1:1; check the address$/mu)
  assert.doesNotMatch(silent, /--url/u)
  assertReported(silent)
  const refused = await doctor(['--url', guard.url, '--key', 'no-key-of-this-guard'])
  assert.match(refused, /refused the key; give an operator key of that guard with --key$/mu)
  assert.ok(refused.includes(`the guard at ${guard.url} refused`), refused)
  assertReported(refused)
})

void test('AC-64: doctor counts two people, one and none as they withdraw, and names nobody', async () => {
  const fresh = await calendarGuard()
  const shown = () => doctor(['--url', fresh.url], '', fresh.root)
  const said: string[] = []
  try {
    for (const actor of ['ann', 'bob']) await fresh.signIn(actor)
    said.push(await shown())
    for (const actor of ['ann', 'bob']) {
      fresh.ask('withdraw', ['--connection', 'calendar', '--actor', actor])
      said.push(await shown())
    }
  } finally {
    await fresh.stop()
  }
  const rows = said.map((text) => /^● calendar: .*$/mu.exec(text)?.[0])
  assert.deepEqual(rows, [
    '● calendar: 2 people signed in',
    '● calendar: 1 person signed in',
    '● calendar: 0 people signed in',
  ])
  for (const text of said) assert.doesNotMatch(text, /\b(?:ann|bob)\b/u)
})
