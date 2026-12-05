// @obligation AC-14
// The Docker proofs can print the machine's and each container's memory while they run, so a runner shut down mid-run
// leaves its last reading in the log.
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

const watchPath = '../scripts/dockerproofs-watch.mjs'
const { reading, startWatch } = (await import(watchPath)) as {
  reading: (run: (command: string, args: string[]) => string[]) => string[]
  startWatch: (env: Record<string, string>, write: (line: string) => void) => () => void
}

void test('AC-14: a reading is the memory row of free and one line per container', () => {
  const calls: string[] = []
  const got = reading((command, args) => {
    calls.push([command, ...args].join(' '))
    return command === 'free'
      ? ['               total        used', 'Mem:           15983        2048', 'Swap:  0 0']
      : ['baori-dockerproofs-postgres-1 120MiB / 15.6GiB']
  })
  assert.deepEqual(got, [
    'Mem:           15983        2048',
    'baori-dockerproofs-postgres-1 120MiB / 15.6GiB',
  ])
  assert.deepEqual(calls, ['free -m', 'docker stats --no-stream --format {{.Name}} {{.MemUsage}}'])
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

void test('AC-14: CI logs memory with its own loop while the proofs run, so the watch stays off there', () => {
  const job = readFileSync(
    join(import.meta.dirname, '..', '.github/workflows/dockerproofs.yml'),
    'utf8',
  )
  assert.match(job, /while sleep 30; do free -m [^\n]*\) &\n\s+npm run test:dockerproofs\n/u)
  assert.doesNotMatch(job, /BAORI_DOCKERPROOFS_WATCH/u, 'the memory would be logged twice')
})
