import assert from 'node:assert/strict'
import { test } from 'node:test'

import { rules } from '../src/connector/index.js'
import { findingsWith } from './connectors/suite-support.js'

const fake = (get: string, create = "() => ({ id: 'n', body: 'b' })"): string =>
  `export default { 'get-note': ${get}, 'create-note': ${create} }\n`

const note = "{ id: 'n', body: 'b' }"

void test('FR-52: a fake that throws on an input its schema accepts does not answer', async () => {
  const findings = await findingsWith({ fake: fake("() => { throw 'down' }") })
  assert.deepEqual(
    findings.map(({ sentence }) => sentence),
    [
      '@baori/connector-sound, tool get-note: fake does not answer: the fake threw on an input ' +
        'its schema accepts. It must answer.',
    ],
  )
})

void test('FR-52: an answer the output schema refuses does not count as an answer', async () => {
  const findings = await findingsWith({ fake: fake('async () => ({ id: 4 })') })
  assert.deepEqual(
    findings.map(({ rule, tool }) => [rule, tool]),
    [[rules.fake, 'get-note']],
  )
  assert.match(findings[0]?.sentence ?? '', /answered with a value its output schema refuses: /u)
})

void test('FR-53: a key value the fake answers with, prints or writes to the error stream is a secret in output', async () => {
  const leaks = [
    `() => ({ id: 'n', body: process.env.NOTES_API_KEY })`,
    `() => { console.log(process.env.NOTES_API_KEY); return ${note} }`,
    `() => { process.stderr.write(process.env.NOTES_API_KEY); return ${note} }`,
  ]
  for (const leak of leaks) {
    const findings = await findingsWith({ fake: fake(leak) })
    assert.deepEqual(
      findings.map(({ rule, tool }) => [rule, tool]),
      [[rules.secret, 'get-note']],
    )
    assert.match(findings[0]?.sentence ?? '', /the value of NOTES_API_KEY was found/u)
  }
})

void test('FR-53: a fake that answers nothing at all has no answer, and a key that was set comes back as it was', async () => {
  process.env.NOTES_API_KEY = 'as-it-was'
  const findings = await findingsWith({ fake: fake('() => undefined') })
  assert.deepEqual(
    findings.map(({ rule }) => rule),
    [rules.fake],
  )
  assert.equal(process.env.NOTES_API_KEY, 'as-it-was')
  Reflect.deleteProperty(process.env, 'NOTES_API_KEY')
  assert.deepEqual(await findingsWith({ fake: 'export const none = 1\n' }), [
    ...(await findingsWith({ fake: 'export default {}\n' })),
  ])
})
