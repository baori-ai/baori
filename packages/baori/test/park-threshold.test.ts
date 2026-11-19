import assert from 'node:assert/strict'
import { test } from 'node:test'

import {
  parkThresholdOf,
  profileOf,
  runFolderDaysOf,
} from '../src/compile/config/park-threshold.js'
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

const profileConfig = (body: string) => (): Promise<unknown> =>
  within({ 'app/.keep': '', 'baori.config.ts': `export const config = { ${body} }\n` }, (root) =>
    runConfig(root),
  )

for (const value of ["'fast'", "'TEST-FAST'", '5']) {
  void test(`a time profile of ${value} stops the build with config-bad-profile`, async () => {
    const sentence = await refuses(profileConfig(`profile: ${value}`)(), 'config-bad-profile')
    assert.match(
      sentence,
      /^baori\.config\.ts sets profile = .*the only time profile is 'test-fast'/,
    )
  })
}

void test('the test-fast profile parks after 2 seconds unless parkThresholdSeconds says otherwise', () => {
  assert.equal(profileOf({ profile: 'test-fast' }), 'test-fast')
  assert.equal(profileOf({}), undefined)
  assert.equal(parkThresholdOf({ profile: 'test-fast' }), 2)
  assert.equal(parkThresholdOf({ profile: 'test-fast', parkThresholdSeconds: 9 }), 9)
})

void test('a project with the test-fast profile reads without complaint', async () => {
  await profileConfig("profile: 'test-fast'")()
})

for (const value of ['0', '1.5', "'14'"]) {
  void test(`B22: run folder days of ${value} stop the build with config-bad-run-folder-days`, async () => {
    const sentence = await refuses(
      profileConfig(`runFolderDays: ${value}`)(),
      'config-bad-run-folder-days',
    )
    assert.match(
      sentence,
      /^baori\.config\.ts sets runFolderDays = .*positive whole number of days/,
    )
  })
}

void test('B22: run folder days are kept as set, absent when baori.config.ts sets none', async () => {
  assert.equal(runFolderDaysOf({ runFolderDays: 30 }), 30)
  assert.equal(runFolderDaysOf({}), undefined)
  await profileConfig('runFolderDays: 30')()
})
