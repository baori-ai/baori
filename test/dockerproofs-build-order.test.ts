// @obligation AC-9
// @obligation AC-11
// @obligation AC-13
// @obligation AC-15
// The Docker proofs build the baori CLI with the packages it imports, so a fresh CI checkout can build it.
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

const root = join(import.meta.dirname, '..')
const script = readFileSync(join(root, 'scripts/dockerproofs.mjs'), 'utf8')
const rootBuild = (
  JSON.parse(readFileSync(join(root, 'package.json'), 'utf8')) as {
    scripts: Record<string, string>
  }
).scripts.build

void test('AC-9: the Docker proofs run the root build, which builds the contract before the framework', () => {
  assert.match(script, /run\('npm', \['run', 'build'\]\)/u)
  assert.doesNotMatch(script, /'build', '-w', 'packages\/baori'/u)
  const contract = (rootBuild ?? '').indexOf('packages/contract')
  const framework = (rootBuild ?? '').indexOf('packages/baori')
  assert.ok(contract !== -1 && framework !== -1 && contract < framework, rootBuild)
})

const workflow = (name: string): string =>
  readFileSync(join(root, '.github/workflows', name), 'utf8')

void test('AC-11: CI runs the Docker proofs two packages at a time, so the containers keep their memory', () => {
  assert.match(
    workflow('dockerproofs.yml'),
    /BAORI_DOCKERPROOFS_PACKAGES: '2'\n\s+BAORI_DOCKERPROOFS_WATCH: '\d+'\n\s+run: npm run test:dockerproofs/u,
  )
})

void test('AC-11: the Go tests check out the whole history, since the rollback proof reads an old commit', () => {
  assert.match(workflow('go-race.yml'), /actions\/checkout@[^\n]+\n\s+with:\n\s+fetch-depth: 0/u)
})

void test('AC-13: CI installs cosign 3, whose sign takes --use-signing-config, and prints disk and memory use after the proofs', () => {
  const job = workflow('dockerproofs.yml')
  assert.match(
    job,
    /sigstore\/cosign-installer@[0-9a-f]{40} # v4\.\d+\.\d+\n\s+with:\n\s+cosign-release: v3\.\d+\.\d+/u,
    'installer v3 cannot install cosign 3; it needs installer v4, pinned to a commit',
  )
  assert.match(job, /if: always\(\)\n\s+run: df -h \/ && free -m && docker system df/u)
})

void test('AC-15: CI runs each round of the Docker proofs on a runner of its own, with go test timing out before the step', () => {
  const job = workflow('dockerproofs.yml')
  assert.match(job, /fail-fast: false\n\s+matrix:\n\s+round: \[rest, connector\]/u)
  assert.match(
    job,
    /timeout-minutes: 50\n\s+env:\n\s+BAORI_DOCKERPROOFS_ROUND: \$\{\{ matrix\.round \}\}\n\s+BAORI_DOCKERPROOFS_TIMEOUT: '40m'/u,
  )
  assert.equal(
    job.match(/if: matrix\.round == 'rest'/gu)?.length,
    3,
    'the WebKit view cases run once, in the rest round',
  )
  assert.match(
    script,
    /LIMIT = process\.env\.BAORI_DOCKERPROOFS_TIMEOUT \|\| '45m'\n.*'-timeout', LIMIT, '\.\/\.\.\.'\]/u,
  )
})
