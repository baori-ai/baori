import assert from 'node:assert/strict'
import { test } from 'node:test'

import { compile, refuses } from './__fixtures__/compile.js'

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
