import assert from 'node:assert/strict'
import { readdirSync, readFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'

import { ciJob, ciText, jobRuns, RUN_CHECKS } from './ci/checks.js'

const root = fileURLToPath(new URL('..', import.meta.url))
const read = (path: string): string => readFileSync(join(root, path), 'utf8')

interface Manifest {
  readonly name: string
  readonly scripts?: Readonly<Record<string, string>>
}

const packages = readdirSync(join(root, 'packages'), { withFileTypes: true })
  .filter((entry) => entry.isDirectory())
  .map((entry) => ({
    dir: `packages/${entry.name}`,
    manifest: JSON.parse(read(`packages/${entry.name}/package.json`)) as Manifest,
  }))

/** The workspace package names a package's own TypeScript imports, which its build needs built first. */
const importedPackages = (dir: string): string[] =>
  readdirSync(join(root, dir), { recursive: true, encoding: 'utf8' })
    .filter((path) => /^(src|app)\/.*\.tsx?$/u.test(path))
    .flatMap((path) => [
      ...read(join(dir, path)).matchAll(/from '((?:@baori\/)?[a-z][a-z-]*)(?:\/[^']*)?'/gu),
    ])
    .map(([, name]) => String(name))

const rootBuild = (): string[] =>
  [
    ...((JSON.parse(read('package.json')) as Manifest).scripts?.build ?? '').matchAll(
      /npm run build --workspace (\S+)/gu,
    ),
  ].map(([, dir]) => String(dir))

void test('the root build builds every package that has a build, each after the workspace packages it needs', () => {
  const order = rootBuild()
  const built = packages.filter(({ manifest }) => manifest.scripts?.build !== undefined)
  assert.deepEqual(
    built.map(({ dir }) => dir).filter((dir) => !order.includes(dir)),
    [],
    'a package with a build script is left out of npm run build, so CI packs it without dist',
  )
  const dirOf = new Map(packages.map(({ dir, manifest }) => [manifest.name, dir]))
  for (const { dir } of built) {
    const needs = [...new Set(importedPackages(dir))]
      .map((name) => dirOf.get(name))
      .filter((need): need is string => need !== undefined && need !== dir)
    for (const need of needs)
      assert.ok(order.indexOf(need) < order.indexOf(dir), `${dir} is built before ${need}`)
  }
})

void test('the Docker proofs build the packages with the root build, so @baori/contract is built before baori', () => {
  const script = read('scripts/dockerproofs.mjs')
  assert.match(script, /run\('npm', \['run', 'build'\]\)/u)
  assert.doesNotMatch(script, /'build', '(-w|--workspace)'/u)
})

void test('the CI Docker proofs run each round on a runner of its own, two packages at a time, with go test timing out before the step', () => {
  const job = ciJob('dockerproofs')
  const step = job.steps.find((each) => each.run?.startsWith(RUN_CHECKS) === true)
  assert.ok(step?.env !== undefined, 'the dockerproofs job does not run the checks')
  assert.equal(step.env.BAORI_DOCKERPROOFS_PACKAGES, '2')
  assert.equal(step.env.BAORI_DOCKERPROOFS_TIMEOUT, '40m')
  assert.ok((step['timeout-minutes'] ?? Infinity) < (job['timeout-minutes'] ?? 0))
})

void test('the CI Docker proofs add swap before they build the images and log the memory, its biggest processes and each container while they run', () => {
  const runs = jobRuns(ciJob('dockerproofs'))
  const swap = runs.findIndex((run) => run.includes('sudo swapon /mnt/proofs.swap'))
  const proofs = runs.findIndex((run) => run.startsWith(`${RUN_CHECKS} --only dockerproofs-`))
  assert.ok(swap !== -1 && swap < proofs, 'no swap is added before the proofs')
  const watch = read('scripts/dockerproofs-watch.mjs')
  assert.match(watch, /run\('free', \['-m'\]\)/u)
  assert.match(watch, /run\('ps', \['-eo', 'rss=,comm=', '--sort=-rss'\]\)/u)
  assert.match(watch, /run\('docker', \['stats', '--no-stream'/u)
  assert.ok(
    runs.some((run) => run.includes('free -m')),
    'nothing logs the memory left after the proofs',
  )
})

void test('the CI Docker proofs install cosign 3, since the signing proof passes it flags cosign 2 does not know', () => {
  assert.match(ciText(), /uses: sigstore\/cosign-installer@[0-9a-f]{40} # v4\.\d+\.\d+\n/u)
  const step = ciJob('dockerproofs').steps.find(
    (each) => each.uses?.startsWith('sigstore/cosign-installer@') === true,
  )
  assert.match(String(step?.with?.['cosign-release']), /^v3\.\d+\.\d+$/u)
  assert.match(read('runtime/cmd/guard/image_registry_sign_test.go'), /--use-signing-config=false/u)
})

void test('every Dockerfile that builds the packages runs the root build, never one workspace alone', () => {
  const dockerfiles = readdirSync(join(root, 'docker'), { recursive: true, encoding: 'utf8' })
    .filter((path) => /(^|\/)([^/]+\.)?Dockerfile$/u.test(path))
    .map((path) => read(join('docker', path)))
  for (const text of dockerfiles)
    assert.doesNotMatch(
      text,
      /npm run build (-w|--workspace)/u,
      'a Dockerfile builds one workspace',
    )
})

void test('the build covers the workspaces that have source, the view last', () => {
  assert.equal(
    (JSON.parse(read('package.json')) as Manifest).scripts?.build,
    [
      'npm run build --workspace packages/contract',
      'npm run build --workspace packages/signer',
      'npm run build --workspace packages/tokens',
      'npm run build --workspace packages/stream-client',
      'npm run build --workspace packages/baori',
      'npm run build --workspace packages/brain',
      'npm run build --workspace packages/create-baori',
      'npm run build --workspace packages/mcp',
      'npm run build --workspace packages/view',
    ].join(' && '),
  )
})
