import assert from 'node:assert/strict'
import {
  existsSync,
  lstatSync,
  mkdirSync,
  mkdtempSync,
  readFileSync,
  realpathSync,
  rmSync,
  symlinkSync,
  writeFileSync,
} from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { after, before, test } from 'node:test'

import type { RunningWorker } from '../src/worker/index.js'
import { context, post, shopRoot, startShop, stated } from './worker-support.js'

const outside = realpathSync(mkdtempSync(join(tmpdir(), 'baori-outside-')))
const secret = join(outside, 'secret.txt')
const linked = join(shopRoot, 'linked')
const linkInProject = join(linked, 'to-secret')
let worker: RunningWorker
let scratch = ''

before(async () => {
  writeFileSync(secret, 'kept')
  rmSync(linked, { recursive: true, force: true })
  mkdirSync(linked, { recursive: true })
  symlinkSync(secret, linkInProject)
  worker = await startShop()
  const report = await post(worker, '/execute', { path: 'reports', input: {}, context })
  scratch = (report.json.output as { tmpdir: string }).tmpdir
})

after(async () => {
  await worker.stop()
  rmSync(linked, { recursive: true, force: true })
  rmSync(outside, { recursive: true, force: true })
})

const tries = (what: string, target: string) =>
  post(worker, '/execute', { path: 'triesIt', input: { what, target }, context })

const isThere = (path: string): boolean => {
  try {
    lstatSync(path)
    return true
  } catch {
    return false
  }
}

const refused: readonly [string, string][] = [
  ['cpSyncOnObject', 'fs.cpSync'],
  ['cpSyncNamed', 'fs.cpSync'],
  ['cpSyncRequired', 'fs.cpSync'],
  ['cpOnObject', 'fs.cp '],
  ['cpNamed', 'fs.cp '],
  ['promisesOnFs', 'fs.promises.cp'],
  ['promisesOnObject', 'fs.promises.cp'],
  ['promisesNamed', 'fs.promises.cp'],
]

for (const [what, name] of refused) {
  void test(`AC-10: ${what} is refused, makes no link, and the outside file stays`, async () => {
    const failure = stated(await tries(what, linked))
    assert.equal(failure.retryable, false)
    assert.match(failure.message, /TriesIt was denied \(ERR_ACCESS_DENIED\)/)
    assert.ok(failure.message.includes(name), failure.message)
    assert.equal(isThere(join(scratch, 'copy')), false)
    assert.equal(readFileSync(secret, 'utf8'), 'kept')
  })
}

const denied: readonly [string, () => string][] = [
  ['symlinkCallback', () => secret],
  ['symlinkPromised', () => secret],
  ['linkCallback', () => secret],
  ['linkOfALink', () => linkInProject],
  ['renameALink', () => linkInProject],
]

for (const [what, target] of denied) {
  void test(`AC-10: ${what} is denied by Node and makes nothing in scratch`, async () => {
    assert.match(stated(await tries(what, target())).message, /ERR_ACCESS_DENIED/)
    for (const made of ['made-link', 'made-hard-link', 'moved-link']) {
      assert.equal(isThere(join(scratch, made)), false, made)
    }
    assert.equal(lstatSync(linkInProject).isSymbolicLink(), true)
    assert.equal(readFileSync(secret, 'utf8'), 'kept')
  })
}

void test('copyFile of a link makes a plain file, and writing to it leaves the outside file', async () => {
  const answer = await tries('copyFileOfALink', linkInProject)
  assert.equal(stated(answer), undefined)
  assert.equal(lstatSync(join(scratch, 'plain-copy')).isSymbolicLink(), false)
  assert.equal(readFileSync(secret, 'utf8'), 'kept')
})

void test('a link planted from outside is followed for a read: a stated limit', async () => {
  const planted = join(scratch, 'note.txt')
  symlinkSync(secret, planted)
  const raw = await post(worker, '/execute', { path: 'inScratch', input: {}, context })
  assert.equal((raw.json.output as { text: string }).text, 'kept')
  rmSync(planted)
})

void test('a link planted from outside is followed for a write: a stated limit', async () => {
  const planted = join(scratch, 'note.txt')
  const victim = join(outside, 'planted-write.txt')
  writeFileSync(victim, 'before')
  symlinkSync(victim, planted)
  const input = { text: 'through the link' }
  const raw = await post(worker, '/execute', { path: 'inScratch', input, context })
  assert.equal(raw.status, 200)
  assert.equal(readFileSync(victim, 'utf8'), 'through the link')
  rmSync(planted)
})

const sqliteWays: readonly [string, RegExp][] = [
  ['sqliteImported', /TriesIt threw: No such built-in module: node:sqlite/],
  ['sqliteRequired', /TriesIt threw: No such built-in module: node:sqlite/],
  ['sqliteBuiltin', /TriesIt threw: Cannot read properties of undefined/],
]

for (const [what, message] of sqliteWays) {
  void test(`AC-10: ${what} cannot reach node:sqlite, retries on a read, and makes no file`, async () => {
    const made = join(outside, `${what}.db`)
    const failure = stated(await tries(what, made))
    assert.match(failure.message, message)
    assert.equal(failure.retryable, true)
    assert.equal(existsSync(made), false)
  })

  void test(`AC-10: ${what} on a write is no answer, and makes no file`, async () => {
    const made = join(outside, `${what}-write.db`)
    const input = { what, target: made }
    const raw = await post(worker, '/execute', { path: 'deniedWrite', input, context })
    assert.equal(raw.status, 500)
    assert.equal(raw.text, '')
    assert.equal(existsSync(made), false)
  })
}
