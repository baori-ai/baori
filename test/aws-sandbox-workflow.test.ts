import assert from 'node:assert/strict'
import { spawnSync } from 'node:child_process'
import { readdirSync, readFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

import { parse } from 'yaml'

import { root } from './aws-sandbox/harness.js'
import { goProof } from './go-proofs/runner.js'

const FILE = '.github/workflows/aws-sandbox-nightly.yml'

interface Step {
  readonly id?: string
  readonly name?: string
  readonly uses?: string
  readonly run?: string
  readonly if?: string
  readonly env?: Record<string, string>
  readonly with?: Record<string, string | number>
}

interface Job {
  readonly steps: Step[]
  readonly 'timeout-minutes': number
  readonly env: Record<string, string>
}

interface Workflow {
  readonly on: Record<string, unknown>
  readonly permissions: Record<string, string>
  readonly concurrency?: { group?: string }
  readonly jobs: Record<string, Job>
}

const text = readFileSync(join(root, FILE), 'utf8')
const workflow = parse(text) as Workflow
const [job] = Object.values(workflow.jobs) as [Job]
const guarded = (step: Step): boolean =>
  step.if?.includes("steps.guard.outputs.ready == 'true'") === true

void test('AC-17: the workflow runs only when started by hand, with OIDC and read-only contents', () => {
  assert.deepEqual(Object.keys(workflow.on), ['workflow_dispatch'])
  assert.doesNotMatch(text, /^\s*(schedule|pull_request|pull_request_target):/mu)
  assert.match(text, /^\s*# schedule:/mu)
  assert.deepEqual(workflow.permissions, { 'id-token': 'write', contents: 'read' })
  const uses = job.steps.flatMap((step) => step.uses ?? [])
  assert.ok(uses.length >= 4)
  for (const action of uses)
    assert.match(action, /^[\w.-]+\/[\w.-]+@[0-9a-f]{40}$/u, `AC-17 ${action}`)
})

void test('AC-18: a guard on the deployer role variable gates every later step', () => {
  const [guard, ...rest] = job.steps as [Step, ...Step[]]
  assert.equal(guard.id, 'guard')
  assert.match(guard.run ?? '', /BAORI_AWS_SANDBOX_DEPLOYER_ROLE_ARN is empty/u)
  assert.equal(guard.env?.ROLE, '${{ vars.BAORI_AWS_SANDBOX_DEPLOYER_ROLE_ARN }}')
  for (const step of rest)
    assert.ok(guarded(step), `AC-18 ${step.name ?? step.uses ?? ''} is not guarded`)
})

void test('AC-18: dispatches queue, and the job outlives the go test timeout', () => {
  assert.equal(workflow.concurrency?.group, 'aws-sandbox')
  const tests = job.steps.find((step) => step.run?.startsWith('go test') === true)
  const minutes = Number(/-timeout (\d+)m/u.exec(tests?.run ?? '')?.[1])
  assert.ok(
    job['timeout-minutes'] > minutes,
    `AC-18 ${String(job['timeout-minutes'])} <= ${String(minutes)}`,
  )
  assert.match(tests?.run ?? '', /-tags awssandbox /u)
  const run = /-run '([^']+)'/u.exec(tests?.run ?? '')?.[1]
  assert.equal(
    run,
    'TestSandbox(ColdStart|AuroraResume|Concurrency|LifecycleTiming|SchedulerLateness|FrontDeskConformance|StoreConformance)$',
  )
})

void test('AC-18: the deployer session is at most two hours in the region from a repo variable', () => {
  const assume = job.steps.filter(
    (step) => step.uses?.startsWith('aws-actions/configure-aws-credentials@') === true,
  )
  assert.equal(assume.length, 2)
  for (const step of assume) {
    assert.ok(Number(step.with?.['role-duration-seconds']) <= 7200)
    assert.equal(step.with?.['aws-region'], '${{ vars.BAORI_AWS_SANDBOX_REGION }}')
  }
  assert.equal(
    assume[0]?.with?.['role-to-assume'],
    '${{ vars.BAORI_AWS_SANDBOX_DEPLOYER_ROLE_ARN }}',
  )
})

void test('AC-18: the sweep runs always, as the sweeper role, and no step touches a private key', () => {
  const steps = job.steps
  const sweep = steps.at(-1)
  assert.match(sweep?.run ?? '', /^node scripts\/aws-sandbox\.mjs sweep --yes /u)
  assert.match(sweep?.if ?? '', /always\(\)/u)
  const role = steps.at(-2)
  assert.match(role?.if ?? '', /always\(\)/u)
  assert.equal(role?.with?.['role-to-assume'], '${{ vars.BAORI_AWS_SANDBOX_SWEEPER_ROLE_ARN }}')
  assert.doesNotMatch(text, /cosign\.key|PRIVATE|COSIGN_PASSWORD|sign-blob|docker build/u)
})

// @obligation AC-51
void test('AC-51: the real-AWS front desk and store suites are in the nightly list and in no pull request job', () => {
  const tests = job.steps.find((step) => step.run?.startsWith('go test') === true)
  for (const name of ['FrontDeskConformance', 'StoreConformance']) {
    assert.ok(tests?.run?.includes(name) === true, `the nightly job does not run ${name}`)
  }
  const folder = join(root, '.github/workflows')
  for (const file of readdirSync(folder)) {
    const text = readFileSync(join(folder, file), 'utf8')
    if (!text.includes('pull_request')) continue
    assert.ok(
      !/awssandbox|TestSandbox/u.test(text),
      `${file} runs a real-AWS suite on a pull request`,
    )
  }
})

// @obligation AC-52
void test('AC-52: the real-AWS suites build only under the awssandbox tag, and the name helper is unit-tested untagged', () => {
  const folder = join(root, 'runtime/internal/drivers/aws/sandbox')
  const suites = readFileSync(join(folder, 'suites_test.go'), 'utf8')
  assert.ok(suites.startsWith('//go:build awssandbox\n'))
  for (const name of ['TestSandboxFrontDeskConformance', 'TestSandboxStoreConformance']) {
    assert.ok(suites.includes(`func ${name}(`), name)
  }
  for (const file of ['names_test.go', 'names_unit_test.go']) {
    assert.ok(!readFileSync(join(folder, file), 'utf8').startsWith('//go:build'), file)
  }
})

const MEASURES = [
  'TestSandboxDataAPILimits',
  'TestSandboxDataAPICallsPerRun',
  'TestSandboxColdAndWarmPercentiles',
  'TestSandboxWarmCopiesUnderLoad',
  'TestSandboxObjectExpiry',
  'TestSandboxCronLateness',
]
const SANDBOX = 'runtime/internal/drivers/aws/sandbox'

// @obligation AC-149
void test('AC-149: with no AWS account every measurement test compiles and skips by its name', () => {
  const source = readFileSync(join(root, SANDBOX, 'measure_test.go'), 'utf8')
  assert.ok(source.startsWith('//go:build awssandbox\n'))
  const written = [...source.matchAll(/^func (Test\w+)\(/gmu)].map(([, name]) => name)
  assert.deepEqual(written, MEASURES)
  const env = Object.fromEntries(
    Object.entries(process.env).filter(([key]) => !/^(BAORI_)?AWS_/u.test(key)),
  )
  const ran = spawnSync(
    'go',
    ['test', '-tags', 'awssandbox', '-count=1', '-v', '-run', `^(${MEASURES.join('|')})$`, '.'],
    { cwd: join(root, SANDBOX), env, encoding: 'utf8' },
  )
  assert.equal(ran.status, 0, ran.stdout + ran.stderr)
  for (const name of MEASURES) {
    assert.ok(ran.stdout.includes(`--- SKIP: ${name} `), `${name} did not skip`)
    assert.ok(
      ran.stdout.includes(`${name} needs a sandbox account: BAORI_AWS_SANDBOX_ACCOUNT is not set`),
    )
  }
})

const sandboxTest = (name: string): string => `internal/drivers/aws/sandbox/${name}`

void test(
  'AC-149: the p95 of fixed samples is the known one',
  goProof(sandboxTest('TestAC149TheP95OfFixedSamplesIsTheKnownOne')),
)

void test(
  'AC-149: the lateness of a schedule counts the first start of each due time',
  goProof(sandboxTest('TestAC149TheLatenessOfAScheduleCountsTheFirstStartOfEachDueTime')),
)

void test(
  'AC-149: the largest size a service takes is found to within the step',
  goProof(sandboxTest('TestAC149TheLargestSizeAServiceTakesIsFoundToWithinTheStep')),
)

void test('AC-149: the sandbox job runs every measure, before its roles end', () => {
  const measures = job.steps.find(
    (step) => step.run?.includes(MEASURES[0]?.slice(11) ?? '') === true,
  )
  const names = /-run 'TestSandbox\(([^)]+)\)\$'/u.exec(measures?.run ?? '')?.[1]?.split('|')
  assert.deepEqual(
    names?.map((name) => `TestSandbox${name}`),
    MEASURES,
  )
  const limits = job.steps.flatMap((step) => /-timeout (\d+)m/u.exec(step.run ?? '')?.[1] ?? [])
  const longest = limits.map(Number).reduce((sum, one) => sum + one, 0)
  assert.ok(job['timeout-minutes'] > longest && job['timeout-minutes'] <= 120)
})

void test('AC-149: the pages that name a measure say it was not run and give no number from it', () => {
  const pages = ['docs/drivers/aws.md', 'docs/drivers/aws-sandbox-run-2026-11.md']
  for (const page of pages) {
    const lines = readFileSync(join(root, page), 'utf8')
      .split('\n')
      .filter((line) => MEASURES.some((name) => line.includes(name)))
    assert.ok(lines.length >= MEASURES.length, `${page} does not name every measure`)
    for (const line of lines) {
      assert.match(line, /not run yet/iu, line)
      assert.doesNotMatch(line, /\d[\d,.]*\s*(ms|s|seconds|minutes|bytes|KB|MB|calls|USD)\b/u, line)
    }
  }
})
