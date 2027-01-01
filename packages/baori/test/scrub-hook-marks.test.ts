import assert from 'node:assert/strict'
import { createHash } from 'node:crypto'
import {
  chmodSync,
  existsSync,
  lstatSync,
  mkdirSync,
  mkdtempSync,
  readdirSync,
  readFileSync,
  symlinkSync,
} from 'node:fs'
import { tmpdir, userInfo } from 'node:os'
import { dirname, join } from 'node:path'
import { Readable } from 'node:stream'
import { test } from 'node:test'

import { fileSessionMarks, marksFolder } from '../src/case/session-marks.js'
import { main } from '../src/cli/main.js'
import { fileAskedStore } from '../src/cli/hook/asked-store.js'
import { scrubHook, type HookSettings } from '../src/cli/hook/scrub-hook.js'
import { marksHome, minute, sessionId } from './egret/proof-support.js'

const start = new Date('2027-01-01T10:00:00Z')
const later = (minutes: number): Date => new Date(start.getTime() + minutes * minute)
const scratch = (): string => mkdtempSync(join(tmpdir(), 'baori-marks-'))
const input = (prompt: string, id: string = sessionId): string =>
  JSON.stringify({ session_id: id, prompt })
const clean = input('Refactor the parser.')
const stopped = input('Write to made.up@example.test')

/** What the hook decides on a message, with these settings and a store of its own. */
const decided = (stdin: string, settings: HookSettings = {}): unknown =>
  scrubHook(stdin, { store: fileAskedStore(scratch()), clock: () => start, ...settings })

void test('AC-99: a session has one empty mark, named by a digest, and each message renews it, a stopped one too', () => {
  const { folder, marks } = marksHome()
  decided(clean, { marks })
  assert.deepEqual(marks.readAt(sessionId), start)
  decided(stopped, { marks, clock: () => later(59) })
  assert.deepEqual(marks.readAt(sessionId), later(59))
  const name = createHash('sha256').update(sessionId).digest('hex')
  assert.deepEqual(readdirSync(folder), [name])
  assert.equal(readFileSync(join(folder, name), 'utf8'), '')
  assert.equal(lstatSync(folder).mode & 0o777, 0o700)
  assert.equal(lstatSync(join(folder, name)).mode & 0o777, 0o600)
})

void test('AC-100: a message that cannot be read and an empty session id leave no mark', () => {
  for (const stdin of ['not json', '{}', input('Refactor the parser.', '')]) {
    const { folder, marks } = marksHome()
    assert.deepEqual(decided(stdin, { marks }), decided(stdin))
    assert.equal(existsSync(folder), false, stdin)
  }
})

/** Mark folders that are not safe, each with the place a mark would land in. */
const unsafe: Readonly<Record<string, (folder: string) => string>> = {
  'a link': (folder) => {
    const target = scratch()
    mkdirSync(dirname(folder), { recursive: true })
    symlinkSync(target, folder)
    return target
  },
  'open to others': (folder) => {
    mkdirSync(folder, { recursive: true })
    chmodSync(folder, 0o755)
    return folder
  },
  'below a link': (folder) => {
    const target = scratch()
    symlinkSync(target, dirname(folder))
    return join(target, 'scrub-marks')
  },
  'below a folder others can write in': (folder) => {
    mkdirSync(folder, { recursive: true, mode: 0o700 })
    chmodSync(dirname(folder), 0o777)
    return folder
  },
}

for (const [what, prepare] of Object.entries(unsafe))
  void test(`AC-100: a mark folder that is ${what} gets no mark and the decision stays the same`, () => {
    for (const stdin of [clean, stopped]) {
      const { folder, marks } = marksHome()
      const place = prepare(folder)
      assert.deepEqual(decided(stdin, { marks }), decided(stdin))
      assert.deepEqual(existsSync(place) ? readdirSync(place) : [], [])
      assert.equal(marks.readAt(sessionId), undefined)
    }
  })

void test('AC-100: HOME does not move the marks: the home folder comes from the user record of the system', () => {
  const given = process.env.HOME
  process.env.HOME = scratch()
  try {
    assert.equal(marksFolder(), join(userInfo().homedir, '.baori', 'scrub-marks'))
    assert.ok(!marksFolder().startsWith(process.env.HOME))
  } finally {
    if (given === undefined) delete process.env.HOME
    else process.env.HOME = given
  }
})

void test('AC-100: a home folder that cannot be found changes no decision', () => {
  const marks = fileSessionMarks(() => {
    throw new Error('this user has no record')
  })
  for (const stdin of [clean, stopped]) assert.deepEqual(decided(stdin, { marks }), decided(stdin))
  assert.equal(marks.readAt(sessionId), undefined)
})

void test('AC-101: marks over a day old are removed and younger ones stay', () => {
  const { folder, marks } = marksHome()
  marks.renew('old', later(-24 * 60 - 1))
  marks.renew('young', later(-23 * 60))
  decided(clean, { marks })
  assert.equal(marks.readAt('old'), undefined)
  assert.deepEqual(marks.readAt('young'), later(-23 * 60))
  assert.equal(readdirSync(folder).length, 2)
})

void test('AC-101: a clean-up that fails lets a clean message through and a stopped one not', () => {
  const { folder, marks } = marksHome()
  mkdirSync(join(folder, 'a'.repeat(64)), { recursive: true, mode: 0o700 })
  const clock = () => new Date('2090-01-01T10:00:00Z')
  assert.deepEqual(decided(clean, { marks, clock }), { stdout: '', code: 0 })
  assert.deepEqual(decided(stopped, { marks, clock }), decided(stopped))
  assert.equal(readdirSync(folder).length, 2)
})

void test('AC-99: baori hook:scrub leaves the mark for the message it reads', async () => {
  const { marks } = marksHome()
  const seams = {
    buildGuard: () => Promise.reject(new Error('no guard')),
    stdin: Readable.from([stopped]),
    marks,
  }
  const out: string[] = []
  const io = { cwd: scratch(), out: (line: string) => out.push(line), err: () => undefined }
  const before = Math.floor(Date.now() / 1000) * 1000
  assert.equal(await main(['hook:scrub'], io, seams), 0)
  assert.match(out.join(''), /"decision":"block"/u)
  assert.ok((marks.readAt(sessionId)?.getTime() ?? 0) >= before)
})
