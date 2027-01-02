// @obligation AC-32
import assert from 'node:assert/strict'
import { spawnSync } from 'node:child_process'
import { mkdtempSync, readdirSync, rmSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { after, test } from 'node:test'

import { floorRefusal } from '../src/floor.ts'
import { cliEntry, createBaori, type Io, type Main } from '../src/index.ts'

const io: Io = { cwd: '/tmp', out: () => undefined, err: () => undefined }

void test('AC-32 (PI-06): npm create baori passes its arguments unchanged to baori create', async () => {
  const seen: (readonly string[])[] = []
  const code = await createBaori(['my app', '--draft', 'draft.json'], io, (args) => {
    seen.push(args)
    return Promise.resolve(7)
  })
  assert.equal(code, 7)
  assert.deepEqual(seen, [['create', 'my app', '--draft', 'draft.json']])
})

void test('AC-56: npm create baori with no flag asks baori create to start with its first example', async () => {
  const seen: (readonly string[])[] = []
  for (const argv of [[], ['my-app']])
    await createBaori(argv, io, (args) => {
      seen.push(args)
      return Promise.resolve(0)
    })
  assert.deepEqual(seen, [
    ['create', '--starter'],
    ['create', 'my-app', '--starter'],
  ])
})

void test('AC-32: npm create baori loads the CLI entry of the installed baori package', async () => {
  const { main } = (await import(cliEntry())) as { main: Main }
  assert.equal(typeof main, 'function')
  assert.equal(main.name, 'main')
})

void test('AC-32: the example flag passes through unchanged', async () => {
  const seen: (readonly string[])[] = []
  const code = await createBaori(['shop', '--example', 'lead-follow-up'], io, (args) => {
    seen.push(args)
    return Promise.resolve(0)
  })
  assert.equal(code, 0)
  assert.deepEqual(seen, [['create', 'shop', '--example', 'lead-follow-up']])
})

void test("AC-55: the floor sentence is baori's own, word for word", async () => {
  const own = (await import(new URL('floor.js', cliEntry()).href)) as {
    floorRefusal: (version: string) => string | undefined
  }
  for (const version of ['18.20.4', '22.11.0', '24.99.0', '25.0.0', '26.1.0'])
    assert.equal(floorRefusal(version), own.floorRefusal(version), version)
})

const empty = mkdtempSync(join(tmpdir(), 'create-baori-floor-'))
after(() => {
  rmSync(empty, { recursive: true, force: true })
})

/** Runs the bin in an empty folder as if on the given Node version. */
const binOn = (version: string) => {
  const pretend = `Object.defineProperty(process, 'versions', { value: { ...process.versions, node: '${version}' } })`
  return spawnSync(
    process.execPath,
    [
      '--import',
      `data:text/javascript,${encodeURIComponent(pretend)}`,
      join(import.meta.dirname, '../bin/create-baori.js'),
      'shop',
      '--example',
      'support-triage',
    ],
    { cwd: empty, encoding: 'utf8' },
  )
}

void test('AC-55: on Node below 25 create-baori exits 1 with that sentence and writes nothing', () => {
  for (const old of ['24.11.0', '25.9.0']) {
    const ran = binOn(old)
    assert.equal(ran.status, 1)
    assert.equal(ran.stderr, `Baori needs Node 26 or newer. This is Node ${old}.\n`)
    assert.equal(ran.stdout, '')
    assert.deepEqual(readdirSync(empty), [])
  }
})
