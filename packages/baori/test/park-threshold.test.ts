import assert from 'node:assert/strict'
import { test } from 'node:test'

import { runConfig } from '../src/compile/config/run-config.js'
import { within } from './config-support.js'
import { compile, refuses } from './__fixtures__/compile.js'

const configOf = (value: string) => (): Promise<unknown> =>
  within(
    {
      'app/.keep': '',
      'baori.config.ts': `export const config = { parkThresholdSeconds: ${value} }\n`,
    },
    (root) => runConfig(root),
  )

for (const value of ['0', '-1', '1.5', "'thirty'"]) {
  void test(`AC-66: parkThresholdSeconds of ${value} stops the build`, async () => {
    const sentence = await refuses(configOf(value)(), 'config-bad-park-threshold')
    assert.match(sentence, /^baori\.config\.ts sets parkThresholdSeconds = .*positive whole number/)
  })
}

void test('AC-66: a project that sets no park threshold carries 30 in plan.json', async () => {
  const plan = await compile('flows/defaults.ts', 'Defaulted')
  assert.equal(plan.parkThreshold, 30)
  assert.equal(plan.modelCallback, '30m')
})

void test('AC-66: a positive whole park threshold is read without complaint', async () => {
  await configOf('45')()
})
