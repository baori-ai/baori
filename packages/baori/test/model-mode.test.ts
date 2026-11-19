import assert from 'node:assert/strict'
import { test } from 'node:test'

import { compile, kindOf, refuses } from './__fixtures__/compile.js'

const modes = 'flows/modes/modes.ts'

void test('AC-50: a callback mode on a public step stops the build with a sentence naming the fix', async () => {
  const sentence = await refuses(compile(modes, 'OpenCallback'), 'model-mode-breaks-live')
  assert.match(sentence, /^Guess asks for mode callback, but its output is public/)
  assert.match(sentence, /Remove the mode, or set it to live\.$/)
})

void test('AC-52: a step asking for batch stops the build until batch is built', async () => {
  const sentence = await refuses(compile(modes, 'Batched'), 'model-mode-batch-not-built')
  assert.match(
    sentence,
    /^Guess asks for mode batch, but the guard does not run model batch jobs yet/,
  )
})

void test('AC-50: a quiet step may ask for callback, and plan.json carries the mode after skill', async () => {
  const step = kindOf(await compile(modes, 'QuietCallback'), 'guess', 'ai')
  assert.equal(step.mode, 'callback')
  const keys = Object.keys(step)
  assert.equal(keys.indexOf('mode'), keys.indexOf('model') + 1)
})

void test('AC-52: a step naming no mode carries none, and a public step may ask for live', async () => {
  const none = kindOf(await compile(modes, 'NoMode'), 'guess', 'ai')
  assert.equal('mode' in none, false)
  const live = kindOf(await compile(modes, 'OpenLive'), 'guess', 'ai')
  assert.equal(live.mode, 'live')
})
