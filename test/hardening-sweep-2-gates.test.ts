import assert from 'node:assert/strict'
import { execFile } from 'node:child_process'
import { existsSync, readFileSync, rmSync } from 'node:fs'
import { dirname, join } from 'node:path'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'
import { promisify } from 'node:util'

import { floorOf, profilePath } from './go-proofs/coverage.js'
import { proves } from './go-proofs/package-proof.js'

const root = fileURLToPath(new URL('..', import.meta.url))
const run = promisify(execFile)
const offlinePackages = [
  './internal/store/postgres/',
  './internal/store/conformance/',
  './internal/memory/conformance/',
  './internal/knowledge/conformance/',
  './internal/suite/',
]

/** The environment of an offline machine: no Postgres server is named. */
function offline(): NodeJS.ProcessEnv {
  const env = { ...process.env }
  delete env.BAORI_STORE_POSTGRES_URL
  return env
}

void test('AC-36: given an offline machine with no Postgres, when npm run test:go runs, then every Go package, the Postgres store package and the conformance harness packages included, reports at least 95% coverage and the command passes with -race', async () => {
  const scripts = (
    JSON.parse(readFileSync(join(root, 'package.json'), 'utf8')) as {
      scripts: Record<string, string>
    }
  ).scripts
  assert.match(
    scripts['test:go'] ?? '',
    /go test -race -covermode=atomic -coverprofile=coverage\.out \.\/\.\.\./,
  )
  assert.match(
    scripts['test:go'] ?? '',
    /node scripts\/go-coverage-floor\.mjs runtime\/coverage\.out runtime$/,
  )
  const profile = profilePath()
  try {
    await run(
      'go',
      [
        'test',
        '-race',
        '-count=1',
        '-covermode=atomic',
        `-coverprofile=${profile}`,
        ...offlinePackages,
      ],
      { cwd: join(root, 'runtime'), env: offline(), maxBuffer: 2 ** 26 },
    )
    const { status, out } = floorOf(profile)
    assert.equal(status, 0, out)
    assert.match(out, /Every Go package of 5 covers at least/)
  } finally {
    rmSync(dirname(profile), { recursive: true, force: true })
  }
})

void test('TD-01M6H4M77A: test:go runs without -race and coverage floor (RL-f26f)', () => {
  const scripts = (
    JSON.parse(readFileSync(join(root, 'package.json'), 'utf8')) as {
      scripts: Record<string, string>
    }
  ).scripts
  assert.doesNotMatch(scripts['test:go'] ?? '', /go test -race -cover \.\/\.\.\./)
  assert.match(scripts['test:go'] ?? '', /-race/)
  assert.match(scripts['test:go'] ?? '', /go-coverage-floor\.mjs/)
  const source = readFileSync(join(root, 'scripts/go-coverage-floor.mjs'), 'utf8')
  assert.equal(source.match(/\b95\b/g)?.length, 1, 'the floor is written in one place')
})

void test(
  'AC-32: given a pre-push hook to which paqad-ai update has appended a block, when a gate job fails, then git push exits non-zero, shown by an integration test that runs the hook with a failing job',
  proves('pre-push-hook.test.ts', '^AC-32: ', '.'),
)

void test(
  'AC-33: given a machine where lefthook is not installed, when the developer pushes, then the push is stopped with a message saying lefthook is missing',
  proves('pre-push-hook.test.ts', '^AC-33: ', '.'),
)

void test(
  'AC-34: given a failed gate job, when the push stops, then the failing job is named, and running paqad-ai update again leaves the hook failing closed',
  proves('pre-push-hook.test.ts', '^AC-34: ', '.'),
)

void test('AC-37: given the repository after the fix, when npm run knip runs, then it exits zero, and it is listed among the gate commands in test/refund-acceptance.test.ts', async () => {
  const refund = readFileSync(join(root, 'test/refund-acceptance.test.ts'), 'utf8')
  const gate = /const gateScripts = \[([^\]]*)\]/u.exec(refund)?.[1] ?? ''
  assert.match(gate, /'knip'/u)
  assert.match(refund, /for \(const script of gateScripts\) npm\(script\)/u)
  const config = readFileSync(join(root, 'knip.json'), 'utf8')
  const knip = JSON.parse(config) as Record<string, unknown>
  assert.equal('ignore' in knip, false)
  assert.deepEqual(knip.ignoreIssues, { 'packages/contract/src/types.ts': ['types'] })
  await run('npm', ['run', 'knip'], { cwd: root, maxBuffer: 2 ** 26 })
})

void test('the tooling tests run the load-timed files alone, after every other file has run together', () => {
  const read = (file: string): string => readFileSync(join(root, file), 'utf8')
  const { scripts } = JSON.parse(read('package.json')) as { scripts: Record<string, string> }
  assert.equal(scripts['test:tooling'], 'node scripts/test-tooling.mjs')
  const script = read('scripts/test-tooling.mjs')
  const alone = /const ALONE = \[([^\]]*)\]/.exec(script)?.[1] ?? ''
  const files = [...alone.matchAll(/'([^']+)'/g)].map((found) => found[1] ?? '')
  assert.deepEqual(files, [
    'test/guard-load-acceptance.test.ts',
    'test/living-view-acceptance.test.ts',
    'test/rules-runner.test.ts',
  ])
  for (const file of files) assert.ok(existsSync(join(root, file)), file)
  assert.match(
    script,
    /run\(\s*\['--test-concurrency=1'\],\s*files\.filter\(\(file\) => ALONE\.includes\(file\)\),?\s*\)/u,
  )
})
