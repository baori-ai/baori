import assert from 'node:assert/strict'
import { mkdtempSync, readdirSync, readFileSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { test } from 'node:test'

import type { Inputs, Step } from './aws-sandbox/harness.js'
import { ACCOUNT, flag, inputsFor, load, root } from './aws-sandbox/harness.js'

// The three real-AWS failures of the sandbox tooling's first run, and the virtual MFA device teardown left behind
// (TD-01M87576FMQ5Y9MSPS83WAYSVV), on the fake runner and an injected clock.

interface RetryStep extends Step {
  readonly retry?: { readonly pauseMs: number; readonly deadlineMs: number }
}
interface Result {
  readonly status: number
  readonly stdout?: string
  readonly stderr?: string
}
type Runner = (argv: string[]) => Result
interface ExecuteDeps {
  readonly runner: Runner
  readonly kinds: Record<string, unknown>
  readonly log: (line: string) => void
  readonly now: () => number
  readonly sleep: (ms: number) => void
}

const { execute } = await load<{ execute: (steps: Step[], deps: ExecuteDeps) => object }>(
  'aws-sandbox/execute.mjs',
)
const { planSetup } = await load<{ planSetup: (inputs: Inputs) => RetryStep[] }>(
  'aws-sandbox/setup.mjs',
)
const { kindsFor } = await load<{
  kindsFor: (inputs: Inputs) => Record<string, (step: Step, runner: Runner) => void>
}>('aws-sandbox/kinds.mjs')
const { planTeardown } = await load<{ planTeardown: (inputs: Inputs) => Step[] }>(
  'aws-sandbox/teardown.mjs',
)

const setupArgs = ['setup', '--account', ACCOUNT, '--alert-email', 'ops@example.com']
const invalidPrincipal =
  'An error occurred (MalformedPolicyDocument) when calling the CreateRole operation: Invalid principal in policy'

async function createRole(): Promise<RetryStep> {
  const step = planSetup(await inputsFor(setupArgs)).find((one) => one.argv?.[2] === 'create-role')
  assert.ok(step !== undefined)
  return step
}

/** Runs the create-role step on a fake clock that a pause moves on, refusing as answers says, call by call. */
function run(
  step: RetryStep,
  answers: readonly string[],
): { error: Error | undefined; calls: number; log: string[]; slept: number } {
  let clock = 0
  let calls = 0
  let slept = 0
  const log: string[] = []
  const runner: Runner = () => {
    const answer = answers[Math.min(calls, answers.length - 1)] ?? ''
    calls += 1
    return answer === '' ? { status: 0, stdout: '{}' } : { status: 254, stderr: answer }
  }
  try {
    execute([step], {
      runner,
      kinds: {},
      log: (line) => log.push(line),
      now: () => clock,
      sleep: (ms) => {
        slept += 1
        clock += ms
      },
    })
    return { error: undefined, calls, log, slept }
  } catch (error) {
    return { error: error as Error, calls, log, slept }
  }
}

// @obligation AC-41
// @obligation AC-42
void test('AC-41 AC-42: create-role refused with Invalid principal is retried on the fake clock, and the attempts and wait are printed', async () => {
  const step = await createRole()
  const passed = run(step, [invalidPrincipal, invalidPrincipal, ''])
  assert.equal(passed.error, undefined)
  assert.equal(passed.calls, 3)
  assert.equal(passed.slept, 2)
  assert.ok(passed.log.some((line) => line.includes('accepted on attempt 3 after 10 s of waiting')))
  const forever = run(step, [invalidPrincipal])
  assert.ok(forever.error?.message.includes('Invalid principal') === true)
  assert.ok(
    step.retry !== undefined && step.retry.deadlineMs <= 120_000,
    'the retry is not bounded',
  )
  assert.equal(forever.calls, Math.floor(step.retry.deadlineMs / step.retry.pauseMs) + 1)
  assert.match(forever.error.message, /Gave up after \d+ attempts and \d+ s of waiting/u)
})

// @obligation AC-43
void test('AC-43: when the retry runs out, the message names IAM propagation and a clean re-run after teardown', async () => {
  const { error } = run(await createRole(), [invalidPrincipal])
  assert.match(error?.message ?? '', /IAM had not yet propagated/u)
  assert.match(error?.message ?? '', /a re-run after teardown starts clean/u)
})

// @obligation AC-44
void test('AC-44: any other IAM refusal stops setup at once with the AWS error', async () => {
  const other =
    'An error occurred (MalformedPolicyDocument) when calling the CreateRole operation: Syntax errors in policy'
  const { error, calls, slept } = run(await createRole(), [other, ''])
  assert.equal(calls, 1)
  assert.equal(slept, 0)
  assert.ok(error?.message.includes('Syntax errors in policy') === true)
})

// @obligation AC-45
void test('AC-45: --ca-file passes that file alone as the extra-ca build context, and a missing file is refused before building', async () => {
  const folder = mkdtempSync(join(tmpdir(), 'baori-ca-'))
  try {
    const ca = join(folder, 'proxy.pem')
    writeFileSync(ca, '-----BEGIN CERTIFICATE-----\nfake\n-----END CERTIFICATE-----\n')
    writeFileSync(join(folder, 'beside.key'), 'a file that must stay here')
    const build = planSetup(await inputsFor([...setupArgs, '--ca-file', ca])).find(
      (step) => step.argv?.[1] === 'buildx',
    )
    const context = flag(build ?? { resource: '' }, '--build-context') ?? ''
    assert.deepEqual(readdirSync(context.replace(/^extra-ca=/u, '')), ['proxy.pem'])
    assert.equal(flag(build ?? { resource: '' }, '--build-arg'), 'EXTRA_CA_FILE=proxy.pem')
    const plain = planSetup(await inputsFor(setupArgs)).find((step) => step.argv?.[1] === 'buildx')
    assert.equal(plain?.argv?.includes('--build-context'), false)
    await assert.rejects(
      inputsFor([...setupArgs, '--ca-file', join(folder, 'none.pem')]),
      /--ca-file .* is not a file/u,
    )
  } finally {
    rmSync(folder, { recursive: true, force: true })
  }
})

/** The Dockerfile's stages, each with its FROM line and body. */
function stages(file = 'docker/runtime/Dockerfile'): { from: string; body: string }[] {
  const text = readFileSync(join(root, file), 'utf8')
  return text
    .split(/^(?=FROM )/mu)
    .filter((part) => part.startsWith('FROM '))
    .map((part) => ({ from: part.split('\n')[0] ?? '', body: part }))
}

// @obligation AC-46
void test('AC-46: the extra CA is used only in the golang and amazonlinux build stages and nothing of it reaches the runtime image', () => {
  const all = stages()
  const final = all.at(-1)
  assert.ok(final?.from.startsWith('FROM public.ecr.aws/lambda/provided') === true, final?.from)
  const empty = all.find((stage) => stage.from.trim() === 'FROM scratch AS extra-ca')
  assert.ok(empty !== undefined, 'without --ca-file, extra-ca is an empty stage')
  assert.equal(
    empty.body.split('\n').filter((line) => line.trim() !== '' && !line.startsWith('#')).length,
    1,
  )
  const using = all.filter((stage) => stage.body.includes('from=extra-ca'))
  assert.deepEqual(
    using.map((stage) => stage.from.split(' ')[1]),
    ['golang:1.27-bookworm', 'amazonlinux:2023'],
  )
  for (const stage of using) assert.match(stage.body, /--mount=type=bind,from=extra-ca/u)
  assert.ok(
    !/extra-ca|EXTRA_CA|ca-certificates|ca-trust|\/etc\/pki|\/etc\/ssl/u.test(final.body),
    final.body,
  )
  for (const copy of final.body.split('\n').filter((line) => line.startsWith('COPY --from='))) {
    assert.ok(!/extra-ca|pki|ssl|certificates/u.test(copy), copy)
  }
})

const dockerfiles = [
  'docker/runtime/Dockerfile',
  'docker/runtime/builder.Dockerfile',
  'docker/runtime/connector.Dockerfile',
  'docker/runtime/standin-egret.Dockerfile',
]

// @obligation AC-802
/**
 * Every stage that reaches the network (npm ci, go mod download) takes the CA, and the CA is never copied or written
 * into a layer: no COPY of it, and the PEM is only read from the mount.
 */
void test('AC-802 (A-19): all four Dockerfiles take the extra CA by bind mount in the stages that reach the network, and no final image holds it', () => {
  for (const file of dockerfiles) {
    const all = stages(file)
    const final = all.at(-1)
    assert.ok(final !== undefined && !final.body.includes('from=extra-ca'), file)
    const empty = all.find((stage) => stage.from.trim() === 'FROM scratch AS extra-ca')
    assert.ok(empty !== undefined, `${file}: without --ca-file, extra-ca is an empty stage`)
    const using = all.filter((stage) => stage.body.includes('from=extra-ca'))
    assert.ok(using.length >= 1, `${file}: no stage takes the extra CA`)
    for (const stage of using) {
      assert.match(stage.body, /RUN --mount=type=bind,from=extra-ca,target=\/extra-ca/u, file)
      assert.match(stage.body, /ARG EXTRA_CA_FILE=""/u, file)
      assert.ok(stage !== final, file)
    }
    for (const stage of all.filter((one) => /npm ci|go mod download/u.test(one.body)))
      assert.ok(using.includes(stage), `${file}: ${stage.from} reaches the network without the CA`)
    assert.ok(
      !/extra-ca|EXTRA_CA|ca-certificates|ca-trust|\/etc\/pki|\/etc\/ssl/u.test(final.body),
      final.body,
    )
    assert.ok(!/^(COPY|ADD)\b.*extra-ca/mu.test(readFileSync(join(root, file), 'utf8')), file)
  }
})

// @obligation AC-802
void test('AC-802 (A-19): dockerproofs.mjs passes --build-context and the CA file name to every image build when --ca-file is given', async () => {
  const text = readFileSync(join(root, 'scripts/dockerproofs.mjs'), 'utf8')
  assert.match(text, /\['docker\/runtime\/Dockerfile', IMAGE\], \.\.\.BUILDER_IMAGES/u)
  assert.match(text, /imageBuild\(file, tag, ca\)/u)
  const images = (await import(join(root, 'scripts/dockerproofs/images.mjs'))) as {
    proofCa: (args: string[], env: Record<string, string>) => string[]
    imageBuild: (file: string, tag: string, ca: string[]) => string[]
  }
  const folder = mkdtempSync(join(tmpdir(), 'baori-ca-'))
  try {
    const ca = join(folder, 'proxy.pem')
    writeFileSync(ca, 'pem')
    writeFileSync(join(folder, 'beside.key'), 'a file that must stay here')
    const given = images.proofCa(['--ca-file', ca], {})
    assert.deepEqual(
      [given[0], ...given.slice(2)],
      ['--build-context', '--build-arg', 'EXTRA_CA_FILE=proxy.pem'],
    )
    assert.deepEqual(readdirSync(given[1]?.replace(/^extra-ca=/u, '') ?? ''), ['proxy.pem'])
    assert.deepEqual(images.proofCa([], {}), [])
    assert.throws(
      () => images.proofCa(['--ca-file', join(folder, 'none.pem')], {}),
      /is not a file/u,
    )
    const argv = images.imageBuild('docker/runtime/builder.Dockerfile', 'baori-builder', given)
    assert.deepEqual(argv.slice(0, 3), ['buildx', 'build', '--load'])
    assert.ok(argv.includes('--build-context'))
    assert.equal(images.imageBuild('f', 't', []).includes('--build-context'), false)
  } finally {
    rmSync(folder, { recursive: true, force: true })
  }
})

const mfaRunner =
  (devices: object[], deleted: string[]): Runner =>
  (argv) => {
    if (argv[2] === 'list-virtual-mfa-devices') {
      assert.ok(argv.includes('Unassigned'))
      return { status: 0, stdout: JSON.stringify({ VirtualMFADevices: devices }) }
    }
    if (argv[2] === 'delete-virtual-mfa-device')
      deleted.push(argv[argv.indexOf('--serial-number') + 1] ?? '')
    return { status: 0, stdout: '{}' }
  }

async function clearMfa(devices: object[]): Promise<string[]> {
  const inputs = await inputsFor(['teardown', '--account', ACCOUNT])
  const step = planTeardown(inputs).find((one) => one.kind === 'clear-unassigned-mfa')
  assert.ok(step !== undefined)
  const deleted: string[] = []
  kindsFor(inputs)['clear-unassigned-mfa']?.(step, mfaRunner(devices, deleted))
  return deleted
}

// @obligation AC-47
// @obligation AC-48
void test('AC-47 AC-48: teardown deletes the unassigned virtual MFA device the sandbox left, and nothing assigned or not its own', async () => {
  const left = `arn:aws:iam::${ACCOUNT}:mfa/baori-sandbox-operator`
  const assigned = `arn:aws:iam::${ACCOUNT}:mfa/baori-sandbox-operator-phone`
  const someone = `arn:aws:iam::${ACCOUNT}:mfa/alice-phone`
  const deleted = await clearMfa([
    { SerialNumber: left },
    { SerialNumber: assigned, User: { UserName: 'baori-sandbox-operator' } },
    { SerialNumber: someone },
  ])
  assert.deepEqual(deleted, [left])
})
