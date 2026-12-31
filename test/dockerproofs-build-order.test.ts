// @obligation AC-9
// @obligation AC-11
// @obligation AC-13
// @obligation AC-15
// The Docker proofs build the baori CLI with the packages it imports, so a fresh CI checkout can build it.
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

import {
  checkNamed,
  ciJob,
  ciJobsRunning,
  ciText,
  jobRuns,
  matrixValues,
  type Step,
} from './ci/checks.js'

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

const proofsStep = (): Step => {
  const step = ciJob('dockerproofs').steps.find(
    (one) => one.run === 'node scripts/checks.mjs --only dockerproofs-${{ matrix.round }} --all',
  )
  assert.ok(step !== undefined, 'the dockerproofs job does not run the round of its matrix')
  return step
}

void test('AC-11: CI runs the Docker proofs two packages at a time, so the containers keep their memory', () => {
  assert.equal(proofsStep().env?.BAORI_DOCKERPROOFS_PACKAGES, '2')
  assert.match(proofsStep().env?.BAORI_DOCKERPROOFS_WATCH ?? '', /^\d+$/u)
  for (const round of ['rest', 'connector'])
    assert.equal(checkNamed(`dockerproofs-${round}`).run, 'npm run test:dockerproofs')
})

void test('AC-11: the Go tests check out the whole history, since the rollback proof reads an old commit', () => {
  const checkout = ciJob('go-race').steps.find(
    (step) => step.uses?.startsWith('actions/checkout@') === true,
  )
  assert.equal(checkout?.with?.['fetch-depth'], 0)
  assert.deepEqual(ciJobsRunning('go-race'), ['go-race'])
})

void test('AC-13: CI installs cosign 3, whose sign takes --use-signing-config, and prints disk and memory use after the proofs', () => {
  const steps = ciJob('dockerproofs').steps
  const cosign = steps.find((step) => step.uses?.startsWith('sigstore/cosign-installer@') === true)
  assert.match(
    ciText(),
    /sigstore\/cosign-installer@[0-9a-f]{40} # v4\.\d+\.\d+\n/u,
    'installer v3 cannot install cosign 3; it needs installer v4, pinned to a commit',
  )
  assert.match(String(cosign?.with?.['cosign-release']), /^v3\.\d+\.\d+$/u)
  const after = steps.slice(steps.indexOf(proofsStep()) + 1)
  assert.ok(
    after.some(
      (step) =>
        step.if === 'always()' &&
        step.run?.startsWith('df -h / && free -m && docker system df') === true,
    ),
    'the job does not print disk and memory use after the proofs',
  )
})

void test('AC-15: CI runs each round of the Docker proofs on a runner of its own, with go test timing out before the step', () => {
  const job = ciJob('dockerproofs')
  assert.equal(job.strategy?.['fail-fast'], true)
  assert.deepEqual(matrixValues(job, 'round'), ['rest', 'connector'])
  assert.deepEqual(matrixValues(job, 'shard'), [
    ...Array.from({ length: 11 }, (_, at) => `${String(at + 1)}/11`),
    '',
  ])
  assert.equal(proofsStep()['timeout-minutes'], 50)
  assert.equal(proofsStep().env?.BAORI_DOCKERPROOFS_TIMEOUT, '40m')
  for (const round of ['rest', 'connector'])
    assert.deepEqual(checkNamed(`dockerproofs-${round}`).env, { BAORI_DOCKERPROOFS_ROUND: round })
  assert.ok(
    !jobRuns(job).some(
      (command) => command.includes('test-workspaces') || command.includes('--only view'),
    ),
    'the WebKit view cases run once, in the view job',
  )
  assert.deepEqual(ciJobsRunning('view'), ['view'])
  assert.ok(
    jobRuns(ciJob('view')).includes('npx playwright install --with-deps chromium webkit firefox'),
  )
  assert.match(
    script,
    /LIMIT = process\.env\.BAORI_DOCKERPROOFS_TIMEOUT \|\| '45m'\n.*'-timeout', LIMIT, '\.\/\.\.\.'\]/u,
  )
})
