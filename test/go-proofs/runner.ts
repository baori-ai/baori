import assert from 'node:assert/strict'
import { execFile } from 'node:child_process'
import { dirname, join } from 'node:path'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'

const root = join(dirname(fileURLToPath(import.meta.url)), '../..')
const modulePrefix = 'github.com/baori-ai/baori/runtime/'
export const GO_PROOF_LIMIT_MS = 600_000

interface GoEvent {
  Action?: string
  Package?: string
  Test?: string
}

const packageOf = (name: string): string => name.slice(0, name.indexOf('/Test'))
const topTestOf = (name: string): string =>
  name.slice(packageOf(name).length + 1).split('/')[0] ?? ''

function resultsOf(proving: readonly string[]): Promise<Map<string, string>> {
  const packages = [...new Set(proving.map((name) => `./${packageOf(name)}`))]
  const names = [...new Set(proving.map(topTestOf))]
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
    execFile(
      'go',
      args,
      { cwd: join(root, 'runtime'), maxBuffer: 2 ** 28, timeout: GO_PROOF_LIMIT_MS },
      (_error, stdout) => {
        const found = new Map<string, string>()
        for (const line of stdout.split('\n').filter((one) => one.startsWith('{'))) {
          const event = JSON.parse(line) as GoEvent
          if (event.Test === undefined || !['pass', 'fail', 'skip'].includes(event.Action ?? ''))
            continue
          const name = `${(event.Package ?? '').replace(modulePrefix, '')}/${event.Test}`
          if (found.get(name) !== 'fail') found.set(name, event.Action ?? '')
        }
        setImmediate(() => {
          resolve(found)
        })
      },
    )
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

const named = new Set<string>()
let batch: Promise<Map<string, string>> | undefined

/**
 * Gives a test body that passes only when each named Go test ran and passed. Every name given in
 * one file joins one batched go test run, started when the first such test runs.
 */
export function goProof(...proving: readonly string[]): () => Promise<void> {
  for (const name of proving) named.add(name)
  return async () => {
    batch ??= resultsOf([...named])
    const found = await batch
    for (const name of proving)
      assert.equal(found.get(name), 'pass', `${name} did not run and pass`)
  }
}

/**
 * Like goProof, for Postgres proofs that are opt-in: a Go test under a postgres or statements
 * package may report itself skipped, never passed, when BAORI_STORE_POSTGRES_URL names no server. A name starting
 * with ? may skip on a named server too: it needs the server with or without the vector
 * extension, and one server has only one of the two.
 */
export function optInProof(...proving: readonly string[]): () => Promise<void> {
  const bare = (name: string): string => name.replace(/^\?/, '')
  for (const name of proving) named.add(bare(name))
  const server = process.env.BAORI_STORE_POSTGRES_URL !== undefined
  return async () => {
    batch ??= resultsOf([...named])
    const found = await batch
    for (const name of proving) {
      const outcome = found.get(bare(name))
      const either = name.startsWith('?')
      const optIn = /\/(postgres|statements)\//u.test(name)
      const skippable = optIn && (!server || either) && outcome === 'skip'
      assert.ok(outcome === 'pass' || skippable, `${name} ${outcome ?? 'did not run'}`)
    }
  }
}
