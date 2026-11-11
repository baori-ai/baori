import assert from 'node:assert/strict'
import { execFile } from 'node:child_process'
import { dirname, join } from 'node:path'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'

import { connectorProofs } from './connectors/guard-proofs.js'

const root = join(dirname(fileURLToPath(import.meta.url)), '..')
const modulePrefix = 'github.com/baori-ai/baori/runtime/'

interface GoEvent {
  Action?: string
  Package?: string
  Test?: string
}

const proving = Object.values(connectorProofs).flat()
const packages = [...new Set(proving.map((name) => `./${dirname(name)}`))]
const names = [...new Set(proving.map((name) => name.slice(dirname(name).length + 1)))]

const results = new Promise<Map<string, string>>((resolve) => {
  const args = ['test', '-race', '-count=1', '-json', '-run', `^(${names.join('|')})$`, ...packages]
  execFile('go', args, { cwd: join(root, 'runtime'), maxBuffer: 2 ** 28 }, (_error, stdout) => {
    const found = new Map<string, string>()
    for (const line of stdout.split('\n').filter((one) => one.startsWith('{'))) {
      const event = JSON.parse(line) as GoEvent
      if (event.Test === undefined || !['pass', 'fail', 'skip'].includes(event.Action ?? ''))
        continue
      const name = `${(event.Package ?? '').replace(modulePrefix, '')}/${event.Test}`
      if (found.get(name) !== 'fail') found.set(name, event.Action ?? '')
    }
    resolve(found)
  })
})

for (const [id, tests] of Object.entries(connectorProofs)) {
  void test(`${id}: the Go tests that prove it run and pass`, async () => {
    const found = await results
    for (const name of tests)
      assert.equal(found.get(name), 'pass', `${id}: ${name} did not run and pass`)
  })
}

void test('AC-16, AC-20, AC-29, AC-30, AC-31, AC-32, AC-33, AC-34, AC-41, AC-58: each criterion the guard proves in Go is in the proof table', () => {
  const proven = [
    'AC-16',
    'AC-20',
    'AC-29',
    'AC-30',
    'AC-31',
    'AC-32',
    'AC-33',
    'AC-34',
    'AC-41',
    'AC-58',
  ]
  assert.deepEqual(Object.keys(connectorProofs).sort(), proven)
  for (const tests of Object.values(connectorProofs)) assert.ok(tests.length > 0)
})
