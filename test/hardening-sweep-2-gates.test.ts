import assert from 'node:assert/strict'
import { execFile } from 'node:child_process'
import { readFileSync, rmSync } from 'node:fs'
import { dirname, join } from 'node:path'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'
import { promisify } from 'node:util'

import { floorOf, profilePath } from './go-proofs/coverage.js'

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
