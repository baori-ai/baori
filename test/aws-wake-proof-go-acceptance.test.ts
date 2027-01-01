// @obligation AC-11
// @obligation LW-04
import assert from 'node:assert/strict'
import { execFile } from 'node:child_process'
import { readFileSync } from 'node:fs'
import { dirname, join } from 'node:path'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'

import { GO_PROOF_LIMIT_MS, goProof } from './go-proofs/runner.js'

const root = join(dirname(fileURLToPath(import.meta.url)), '..')
const name = 'TestAC11AScheduledWakeOnTheAgentImageIsHandledOnceOnTheDataAPIStore'
const proofFile = 'runtime/cmd/deploy/aws_wake_dockerproofs_test.go'
const helperFile = 'runtime/cmd/deploy/aws_wake_helpers_dockerproofs_test.go'
const entry = 'docs/instructions/tech-debt/TD-01M88GCXZ9Q57DQG6J1SAF66VR.md'
const read = (path: string): string => readFileSync(join(root, path), 'utf8')

const listed = (): Promise<string> =>
  new Promise((resolve) => {
    const args = ['test', '-tags', 'dockerproofs', '-list', `^${name}$`, './cmd/deploy']
    execFile(
      'go',
      args,
      { cwd: join(root, 'runtime'), timeout: GO_PROOF_LIMIT_MS },
      (error, stdout, stderr) => {
        resolve(error === null ? stdout : `${error.message}\n${stderr}`)
      },
    )
  })

/** A Docker proof: it lives behind the dockerproofs tag, which npm run test:dockerproofs builds and runs. */
void test('AC-11: one scheduled wake delivered twice on the agent image is handled once on the Data API store', async () => {
  const source = read(proofFile)
  assert.ok(source.startsWith('//go:build dockerproofs\n'), `${proofFile} is not dockerproofs`)
  assert.match(source, new RegExp(`\\nfunc ${name}\\(t \\*testing\\.T\\) \\{`, 'u'))
  const proof = `${source}\n${read(helperFile)}`
  for (const step of ['"--push"', '"--image"', 'FROM ', 'Unschedule', 'wake-claim', 'runs']) {
    assert.ok(proof.includes(step), `the proof does not hold ${step}`)
  }
  const out = await listed()
  assert.match(out, new RegExp(`^${name}$`, 'mu'), `go test -list did not find ${name}:\n${out}`)
})

void test('AC-11: the scheduler event shape is pinned once, from the dated AWS page', () => {
  const source = read(proofFile)
  assert.match(source, /managing-schedule-context-attributes\.html/u)
  assert.match(source, /read on 2026-11-28/u)
  assert.equal(source.match(/schedulerEvent\s+=\s+`/gu)?.length, 1)
  assert.match(source, /<aws\.scheduler\.scheduled-time>/u)
})

void test('AC-11: the emulator wiring stays in test code and the compose file', () => {
  const script = read('scripts/dockerproofs.mjs')
  assert.match(script, /BAORI_TEST_AWS_LAMBDA_ENDPOINT: 'http:\/\/aws-router:8080'/u)
  assert.match(
    read('docker/compose.aws.yaml'),
    /FLOCI_SERVICES_LAMBDA_DOCKER_NETWORK: baori-aws-lambda/u,
  )
  assert.match(read(proofFile), /emulated/u)
})

void test('AC-11: the scheduler wakes entry is closed and says which half was emulated', () => {
  const text = read(entry)
  assert.match(text, /^status: "closed"$/mu)
  assert.match(text, /closed_reason: ".*01M8H38H04P9R43F3F1S7BHCNW/u)
  assert.match(text, /emulated/u)
})

void test(
  'AC-11: the ping is answered once the guard serves, and a deploy sends the first one itself',
  goProof(
    'cmd/bootstrap/TestAC11ThePingIsAnsweredOnlyOnceTheGuardServes',
    'cmd/bootstrap/TestAC11APingToAGuardThatEndedIsAnErrorAndEndsTheCopy',
    'internal/drivers/aws/driver/TestAC11ADeployAndARollbackMakeTheFirstCallOfTheLiveVersion',
    'internal/drivers/aws/driver/TestAC11AFirstCallThatFailsLeavesTheDeployDone',
  ),
)

void test('AC-11: the proof fails when the armed schedule does not fire', () => {
  const source = read(proofFile)
  assert.match(source, /p\.armed\(t, environment\.ID, name\)/u)
  assert.match(source, /if !fired \{\n\t\tt\.Fatal\(/u)
})
