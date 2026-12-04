import assert from 'node:assert/strict'
import { readdirSync, readFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'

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

void test('the CI Docker proofs run one package at a time with two hours to finish, since four at once beside the containers ran the runner out of memory', () => {
  const job = read('.github/workflows/dockerproofs.yml')
  assert.match(job, /BAORI_DOCKERPROOFS_PACKAGES: '1'\n\s+run: \|\n/u)
  assert.match(job, /timeout-minutes: 120\n/u)
})

void test('the CI Docker proofs add swap before they build the images and log the memory, its biggest processes and each container while they run', () => {
  const job = read('.github/workflows/dockerproofs.yml')
  const swap = job.indexOf('sudo swapon /mnt/proofs.swap')
  const proofs = job.indexOf('npm run test:dockerproofs')
  assert.ok(swap !== -1 && swap < proofs, 'no swap is added before the proofs')
  assert.match(job, /\(while sleep 30; do free -m [^\n]*\) &\n\s+npm run test:dockerproofs\n/u)
  assert.match(
    job,
    /while sleep 30; do free -m [^\n]*ps -eo rss,comm --sort=-rss[^\n]*docker stats --no-stream/u,
  )
  assert.match(
    job,
    /- name: The memory left after the proofs\n\s+if: always\(\)\n\s+run: free -m\n/u,
  )
})

void test('the CI Docker proofs install cosign 3, since the signing proof passes it flags cosign 2 does not know', () => {
  const job = read('.github/workflows/dockerproofs.yml')
  assert.match(
    job,
    /uses: sigstore\/cosign-installer@v4\.\d+\.\d+\n\s+with:\n\s+cosign-release: 'v3\.\d+\.\d+'\n/u,
  )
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
