import assert from 'node:assert/strict'
import { execFile } from 'node:child_process'
import { dirname, join } from 'node:path'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'

const root = join(dirname(fileURLToPath(import.meta.url)), '../..')
const modulePrefix = 'github.com/baori-ai/baori/runtime/'

interface GoEvent {
  Action?: string
  Package?: string
  Test?: string
}

function resultsOf(proving: readonly string[]): Promise<Map<string, string>> {
  const packages = [...new Set(proving.map((name) => `./${dirname(name)}`))]
  const names = [...new Set(proving.map((name) => name.slice(dirname(name).length + 1)))]
  return new Promise((resolve) => {
    const args = [
      'test',
      '-race',
      '-count=1',
      '-json',
      '-run',
      `^(${names.join('|')})$`,
      ...packages,
    ]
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
}

/**
 * Runs the Go tests a proof table names, once, and gives one test per criterion that passes only
 * when each of its Go tests ran and passed. A table is criterion id to package/TestName.
 */
export function goProofs(proofs: Readonly<Record<string, readonly string[]>>): void {
  const results = resultsOf(Object.values(proofs).flat())
  for (const [id, tests] of Object.entries(proofs)) {
    void test(`${id}: the Go tests that prove it run and pass`, async () => {
      const found = await results
      for (const name of tests)
        assert.equal(found.get(name), 'pass', `${id}: ${name} did not run and pass`)
    })
  }
}
