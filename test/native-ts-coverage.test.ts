// @obligation AC-16
// @obligation AC-20
// The packages whose coverage tsx miscounted run on Node's own TypeScript support, and CI keeps the Go cache warm.
import assert from 'node:assert/strict'
import { readdirSync, readFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

import { ciJob, jobRuns } from './ci/checks.js'

const root = join(import.meta.dirname, '..')
const read = (path: string): string => readFileSync(join(root, path), 'utf8')
const NATIVE = ['signer', 'mcp', 'brain', 'stream-client', 'create-baori']

void test('AC-16: the five packages test with node --test at the 95% floors and build .ts imports to .js', () => {
  for (const name of NATIVE) {
    const pkg = JSON.parse(read(`packages/${name}/package.json`)) as {
      scripts: Record<string, string>
    }
    const command = pkg.scripts.test ?? ''
    assert.match(command, /^node (--import \S+ )?--test /u, name)
    for (const floor of ['lines', 'branches', 'functions'])
      assert.ok(command.includes(`--test-coverage-${floor}=95`), `${name} ${floor}`)
    const config = JSON.parse(read(`packages/${name}/tsconfig.json`)) as {
      compilerOptions: Record<string, unknown>
    }
    assert.equal(config.compilerOptions.rewriteRelativeImportExtensions, true, name)
  }
})

/** The jobs that build the published programs or compare two builds: they start from no cache (issue 155, AC-26). */
const NO_CACHE = [
  'checks.yml runtime-binaries',
  'checks.yml same-bytes',
  'npm-release.yml runtime-binaries',
  'presence-helpers.yml publish',
]

const uncached = (name: string): RegExp =>
  name.startsWith('presence-helpers.yml ')
    ? /go-version-file: helpers\/presence\/linux\/go\.mod\n\s+cache: false\n/u
    : /go-version-file: runtime\/go\.mod\n\s+cache: false\n/u

void test('AC-20: every setup-go restores the Go cache from runtime/go.sum but in the jobs that build what is published, and CI builds the guard before the suites', () => {
  const workflows = readdirSync(join(root, '.github/workflows')).filter((one) =>
    one.endsWith('.yml'),
  )
  const jobs = workflows.flatMap((file) =>
    read(`.github/workflows/${file}`)
      .split(/^(?= {2}[\w-]+:$)/mu)
      .map((text) => ({ text, name: `${file} ${/^ {2}([\w-]+):/u.exec(text)?.[1] ?? ''}` })),
  )
  const setups = jobs.flatMap(({ text, name }) =>
    text
      .split(/actions\/setup-go@/u)
      .slice(1)
      .map((step) => ({ step, name })),
  )
  const cached = /go-version-file: runtime\/go\.mod\n\s+cache-dependency-path: runtime\/go\.sum/u
  const helper =
    /go-version-file: helpers\/presence\/linux\/go\.mod\n\s+cache-dependency-path: helpers\/presence\/linux\/go\.sum/u
  const others = setups.filter(({ step, name }) =>
    name === 'presence-helpers.yml linux' ? !helper.test(step) : !cached.test(step),
  )
  for (const { step, name } of others) assert.match(step, uncached(name), name)
  const without = others.map(({ name }) => name)
  assert.deepEqual(without, NO_CACHE)
  for (const name of ['framework', 'view']) {
    const runs = jobRuns(ciJob(name))
    const guard = runs.indexOf('go build -o "$RUNNER_TEMP/guard" ./cmd/guard')
    assert.ok(guard !== -1, `the ${name} job does not build the guard`)
    assert.ok(guard < runs.indexOf(`node scripts/checks.mjs --only ${name} --all`), name)
  }
})
