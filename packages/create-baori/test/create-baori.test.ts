// @obligation AC-32
import assert from 'node:assert/strict'
import { test } from 'node:test'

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
