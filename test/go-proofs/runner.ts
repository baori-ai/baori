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
  Output?: string
}

interface Results {
  found: Map<string, string>
  said: Map<string, string[]>
  run: string
}

const packageOf = (name: string): string => name.slice(0, name.indexOf('/Test'))
const topTestOf = (name: string): string =>
  name.slice(packageOf(name).length + 1).split('/')[0] ?? ''

const whyOf = (results: Results, name: string): string => {
  const lines = results.said.get(name)
  if (lines === undefined || results.found.get(name) === 'pass') return results.run
  return lines.join('')
}

const ENDS = new Set(['pass', 'fail', 'skip'])

const tested = (event: GoEvent, results: Results): void => {
  const where = (event.Package ?? '').replace(modulePrefix, '')
  const test = event.Test ?? ''
  const action = event.Action ?? ''
  const top = `${where}/${test.split('/')[0] ?? ''}`
  if (action === 'output')
    results.said.set(top, [...(results.said.get(top) ?? []), event.Output ?? ''])
  if (ENDS.has(action) && results.found.get(`${where}/${test}`) !== 'fail')
    results.found.set(`${where}/${test}`, action)
}

const eventsOf = (stdout: string): Results => {
  const results: Results = { found: new Map(), said: new Map(), run: '' }
  for (const line of stdout.split('\n').filter((one) => one.startsWith('{'))) {
    const event = JSON.parse(line) as GoEvent
    if (event.Test !== undefined) tested(event, results)
  }
  return results
}

function resultsOf(proving: readonly string[]): Promise<Results> {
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
      (error, stdout, stderr) => {
        const found = eventsOf(stdout)
        const ended = error === null ? '' : `go ${args.join(' ')}: ${error.message}\n`
        found.run = `${ended}${stderr}`
        setImmediate(() => {
          resolve(found)
        })
      },
    )
  })
}

const proved = (results: Results, name: string, outcome: string | undefined): string =>
  `${name} ${outcome ?? 'did not run'}, and go test said:\n${whyOf(results, name)}`

/**
 * Runs the Go tests a proof table names, once, and gives one test per criterion that passes only
 * when each of its Go tests ran and passed. A table is criterion id to package/TestName.
 */
export function goProofs(proofs: Readonly<Record<string, readonly string[]>>): void {
  const results = resultsOf(Object.values(proofs).flat())
  for (const [id, tests] of Object.entries(proofs)) {
    void test(`${id}: the Go tests that prove it run and pass`, async () => {
      const found = await results
      for (const name of tests) {
        const outcome = found.found.get(name)
        assert.equal(outcome, 'pass', `${id}: ${proved(found, name, outcome)}`)
      }
    })
  }
}

const named = new Set<string>()
let batch: Promise<Results> | undefined

/**
 * Gives a test body that passes only when each named Go test ran and passed. Every name given in
 * one file joins one batched go test run, started when the first such test runs.
 */
export function goProof(...proving: readonly string[]): () => Promise<void> {
  for (const name of proving) named.add(name)
  return async () => {
    batch ??= resultsOf([...named])
    const found = await batch
    for (const name of proving) {
      const outcome = found.found.get(name)
      assert.equal(outcome, 'pass', proved(found, name, outcome))
    }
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
      const outcome = found.found.get(bare(name))
      const either = name.startsWith('?')
      const optIn = /\/(postgres|statements)\//u.test(name)
      const skippable = optIn && (!server || either) && outcome === 'skip'
      assert.ok(outcome === 'pass' || skippable, proved(found, bare(name), outcome))
    }
  }
}
