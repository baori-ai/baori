// @obligation AC-14
// The Docker proofs can print the machine's and each container's memory while they run, so a runner shut down mid-run
// leaves its last reading in the log.
import assert from 'node:assert/strict'
import { test } from 'node:test'

import { ciJob } from './ci/checks.js'

const watchPath = '../scripts/dockerproofs-watch.mjs'
const { reading, startWatch } = (await import(watchPath)) as {
  reading: (run: (command: string, args: string[]) => string[]) => string[]
  startWatch: (env: Record<string, string>, write: (line: string) => void) => () => void
}

void test('AC-14: a reading is the memory row of free, one line per container and the five largest processes', () => {
  const calls: string[] = []
  const answers: Record<string, string[]> = {
    free: ['               total        used', 'Mem:           15983        2048', 'Swap:  0 0'],
    docker: ['baori-dockerproofs-postgres-1 120MiB / 15.6GiB'],
    ps: ['12000000 connector.test', ' 900000 dockerd', '1 a', '1 b', '1 c', '1 d'],
  }
  const got = reading((command, args) => {
    calls.push([command, ...args].join(' '))
    return answers[command] ?? []
  })
  assert.deepEqual(got, [
    'Mem:           15983        2048',
    'baori-dockerproofs-postgres-1 120MiB / 15.6GiB',
    'rss 12000000 connector.test',
    'rss 900000 dockerd',
    'rss 1 a',
    'rss 1 b',
    'rss 1 c',
  ])
  assert.deepEqual(calls, [
    'free -m',
    'docker stats --no-stream --format {{.Name}} {{.MemUsage}}',
    'ps -eo rss=,comm= --sort=-rss',
  ])
})

void test('AC-14: the watch stays off unless the setting names whole seconds', () => {
  const written: string[] = []
  for (const value of ['', '0', '-5', '1.5', 'often']) {
    const stop = startWatch({ BAORI_DOCKERPROOFS_WATCH: value }, (line) => written.push(line))
    stop()
  }
  const stop = startWatch({}, (line) => written.push(line))
  stop()
  assert.deepEqual(written, [])
})

void test('AC-14: CI turns the watch on every 20 seconds for the Docker proofs', () => {
  const step = ciJob('dockerproofs').steps.find(
    (one) => one.run?.startsWith('node scripts/checks.mjs --only dockerproofs-') === true,
  )
  assert.equal(step?.env?.BAORI_DOCKERPROOFS_WATCH, '20')
})
