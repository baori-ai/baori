import assert from 'node:assert/strict'
import { existsSync, rmSync } from 'node:fs'
import { test } from 'node:test'

import { compileAgent } from '../src/index.js'
import { compile, refuses, rootOf } from './__fixtures__/compile.js'
import { madeBySqlite, madeByWrite } from './__fixtures__/sqlite-routes-files.js'

const purity = (name: string) => compile('flows/purity.ts', name)

void test('the permission model refuses a mapping that writes a file (AC-17)', async () => {
  const message = await refuses(purity('Writes'), 'denied')
  assert.match(message, /^FindOrder has a mapping on line 1 of the Writes flow/)
})

void test('the child refuses a read outside the project (AC-12)', async () => {
  const message = await refuses(purity('Reads'), 'impure-mapping')
  assert.doesNotMatch(message, /localhost/)
})

void test('the permission model refuses a mapping that starts a process (AC-17)', async () => {
  await refuses(purity('Spawns'), 'denied')
})

void test('the permission model refuses a mapping that opens a socket (AC-17)', async () => {
  await refuses(purity('Dials'), 'denied')
})

void test('the child refuses a mapping that reads the clock (AC-12)', async () => {
  const message = await refuses(purity('Clock'), 'impure-mapping')
  assert.match(message, /that reads the clock\. Mappings must be pure/)
})

void test('a mapping that never returns is stopped at the time limit', async () => {
  const message = await refuses(
    compile('flows/purity.ts', 'Spins', { limitMs: 1500 }),
    'evaluator-stopped',
  )
  assert.match(message, /it ran longer than the time limit/)
})

void test('AC-1: top-level code in the agent file runs only in the sealed child and writes nothing outside', async () => {
  const made = [madeBySqlite, madeByWrite]
  for (const file of made) rmSync(file, { force: true })
  try {
    const plan = await compile('flows/sqlite-routes.ts', 'SqliteRoutes')
    assert.equal(plan.agent, 'shop')
    assert.equal(existsSync(madeBySqlite), false)
    assert.equal(existsSync(madeByWrite), false)
  } finally {
    for (const file of made) rmSync(file, { force: true })
  }
})

for (const [file, name] of [
  ['flows/prints/junk.ts', 'PrintsJunk'],
  ['flows/prints/plan.ts', 'PrintsPlan'],
] as const) {
  void test(`AC-2: an agent file that prints to the child's stdout (${name}) is refused`, async () => {
    const message = await refuses(compile(file, name), 'evaluator-stopped')
    assert.match(message, /it did not answer one plan or one problem/)
  })
}

void test('AC-3: an agent file importing node:sqlite at the top stops the compile child', async () => {
  const run = compileAgent({ root: rootOf('worker-sqlite'), agent: 'keeps' })
  const message = await refuses(run, 'evaluator-stopped')
  assert.match(message, /No such built-in module: node:sqlite/)
})

void test('AC-3: an agent file that throws on import answers module-failed', async () => {
  const message = await refuses(
    compile('flows/broken/broken-module.ts', 'Nothing'),
    'module-failed',
  )
  assert.match(message, /flows\/broken\/broken-module\.ts/)
})

void test('AC-3: an export that is not an Agent answers not-an-agent', async () => {
  const message = await refuses(compile('flows/happy.ts', 'Nothing'), 'not-an-agent')
  assert.match(message, /Nothing/)
})

void test('a plain error thrown from flow() comes out of the compile as it was thrown', async () => {
  await assert.rejects(compile('flows/broken/throws-in-flow.ts', 'ThrowsInFlow'), (error) => {
    assert.ok(error instanceof Error)
    assert.equal(error.constructor, Error)
    assert.equal(error.message, 'the flow is not ready')
    return true
  })
})
