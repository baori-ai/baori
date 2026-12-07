import assert from 'node:assert/strict'
import { mkdtempSync, readFileSync, rmSync, statSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join, relative } from 'node:path'
import { test } from 'node:test'

import type { Inputs, State, Step } from './aws-sandbox/harness.js'
import { ACCOUNT, flag, inputsFor, listOf, load, root, statements } from './aws-sandbox/harness.js'

interface Setup {
  planSetup: (inputs: Inputs, state?: State) => Step[]
  closing: (inputs: Inputs) => string
}

const setup = await load<Setup>('aws-sandbox/setup.mjs')
const { execute } = await load<{
  execute: (steps: Step[], deps: { runner: () => never; kinds: object; log: () => void }) => void
}>('aws-sandbox/execute.mjs')

/** Writes the env file the way a run does: a write-env step whose captures fill its placeholders. */
const writeEnv = (path: string, values: Record<string, string>): void => {
  const step = { resource: 'env file', kind: 'write-env', path, values }
  execute([step], { runner: () => assert.fail('no call'), kinds: {}, log: () => undefined })
}

const base = ['setup', '--account', ACCOUNT, '--alert-email', 'ops@example.com']
const planned = async (extra: string[] = [], state?: State): Promise<Step[]> =>
  setup.planSetup(await inputsFor([...base, ...extra]), state)
const TAG = 'Key=baori:sandbox,Value=nightly'
const creates = (plan: Step[]): Step[] =>
  plan.filter((step) => (step.argv?.[2] ?? '').startsWith('create-'))

void test('AC-4: every create in the setup plan carries baori:sandbox=nightly', async () => {
  const plan = await planned(['--github-repo', 'baori-ai/baori'])
  const made = creates(plan)
  const kinds = made.map((step) => `${step.argv?.[1] ?? ''} ${step.argv?.[2] ?? ''}`)
  for (const want of [
    'iam create-user',
    'iam create-role',
    'iam create-policy',
    'rds create-db-cluster',
  ].concat(['rds create-db-instance', 'ecr create-repository', 'budgets create-budget'])) {
    assert.ok(kinds.includes(want), `AC-4 the plan has no ${want}`)
  }
  for (const step of made) {
    assert.ok(step.argv?.includes(TAG) === true, `AC-4 ${step.resource} is created untagged`)
  }
  const secret = plan.find((step) => step.argv?.[2] === 'tag-resource')
  assert.equal(flag(secret ?? { resource: '' }, '--secret-id'), '{{secretArn}}')
})

void test('AC-4: the roles are sandbox-deployer and sandbox-sweeper, outside baori-*', async () => {
  const roles = (await planned()).filter((step) => step.argv?.[2] === 'create-role')
  assert.deepEqual(
    roles.map((step) => flag(step, '--role-name')),
    ['sandbox-deployer', 'sandbox-sweeper'],
  )
  assert.equal(flag(roles[0] ?? { resource: '' }, '--max-session-duration'), '43200')
})

void test('AC-4: the deployer holds exactly the awspolicy output and the harness-only policy', async () => {
  const plan = await planned()
  const printer = plan.find((step) => step.argv?.[0] === 'go')
  assert.deepEqual(printer?.argv?.slice(0, 3), ['go', 'run', './cmd/awspolicy'])
  assert.equal(printer.capture, 'needed')
  const attached = plan
    .filter(
      (step) =>
        step.argv?.[2] === 'attach-role-policy' && flag(step, '--role-name') === 'sandbox-deployer',
    )
    .map((step) => flag(step, '--policy-arn'))
  const policy = (name: string): string => `arn:aws:iam::${ACCOUNT}:policy/${name}`
  assert.deepEqual(attached, [policy('baori-needed'), policy('baori-sandbox-harness')])
  const document = (name: string): string | undefined =>
    flag(
      plan.find((step) => flag(step, '--policy-name') === name) ?? { resource: '' },
      '--policy-document',
    )
  assert.equal(document('baori-needed'), '{{needed}}')
  const harness = statements(document('baori-sandbox-harness'))
  const resourceOf = (prefix: string): string[] =>
    harness
      .filter((one) => listOf(one.Action).every((a) => a.startsWith(prefix)))
      .flatMap((one) => listOf(one.Resource))
  assert.deepEqual(resourceOf('rds-data:'), [
    `arn:aws:rds:eu-west-3:${ACCOUNT}:cluster:baori-sandbox`,
  ])
  assert.deepEqual(resourceOf('secretsmanager:'), ['{{secretArn}}'])
  assert.deepEqual(resourceOf('lambda:'), [
    '*',
    `arn:aws:lambda:eu-west-3:${ACCOUNT}:function:baori-*`,
  ])
})

void test('AC-5: a GitHub repository is trusted only on its main branch, aud and sub pinned', async () => {
  const plan = await planned(['--github-repo', 'baori-ai/baori'])
  for (const role of plan.filter((step) => step.argv?.[2] === 'create-role')) {
    const github = statements(flag(role, '--assume-role-policy-document')).find(
      (one) => one.Sid === 'GitHubMain',
    )
    assert.deepEqual(github?.Condition, {
      StringEquals: {
        'token.actions.githubusercontent.com:aud': 'sts.amazonaws.com',
        'token.actions.githubusercontent.com:sub': 'repo:baori-ai/baori:ref:refs/heads/main',
      },
    })
    assert.doesNotMatch(JSON.stringify(github), /\*|StringLike/u)
  }
  for (const bad of ['', 'baori', 'a/b/c', 'own*/repo', 'owner/..', 'owner/repo:ref']) {
    await assert.rejects(
      planned(['--github-repo', bad]),
      /github-repo/u,
      `AC-5 ${bad} is not refused`,
    )
  }
})

void test('AC-6: the operator may only assume the two sandbox roles with MFA, and gets no key', async () => {
  const plan = await planned()
  const document = flag(
    plan.find((step) => flag(step, '--policy-name') === 'baori-sandbox-operator') ?? {
      resource: '',
    },
    '--policy-document',
  )
  assert.deepEqual(statements(document), [
    {
      Sid: 'AssumeSandboxRoles',
      Effect: 'Allow',
      Action: 'sts:AssumeRole',
      Resource: [
        `arn:aws:iam::${ACCOUNT}:role/sandbox-deployer`,
        `arn:aws:iam::${ACCOUNT}:role/sandbox-sweeper`,
      ],
      Condition: { Bool: { 'aws:MultiFactorAuthPresent': 'true' } },
    },
  ])
  const calls = plan.map((step) => step.argv?.[2] ?? '')
  assert.ok(!calls.includes('create-access-key') && !calls.includes('create-login-profile'))
})

void test('AC-9: a re-run after the roles, cluster, repository and budget exist creates none of them', async () => {
  const exists = new Set([
    'user',
    'role:sandbox-deployer',
    'role:sandbox-sweeper',
    'cluster',
    'instance',
  ])
  for (const key of ['repository', 'budget', 'image', 'keypair', 'provider']) exists.add(key)
  for (const name of [
    'baori-needed',
    'baori-sandbox-harness',
    'baori-sandbox-sweeper',
    'baori-sandbox-operator',
  ]) {
    exists.add(`policy:${name}`)
  }
  const plan = await planned(['--github-repo', 'baori-ai/baori'], { exists })
  assert.deepEqual(
    creates(plan).map((step) => step.argv?.[2]),
    Array(4).fill('create-policy-version'),
  )
  assert.ok(
    !plan.some((step) => step.argv?.[0] === 'docker' || step.argv?.[1] === 'generate-key-pair'),
  )
})

void test('AC-10: the env file holds exactly the keys the Go sources read, outside the repository', async () => {
  const read = (path: string): string => readFileSync(join(root, path), 'utf8')
  const keys = [
    ...read('runtime/internal/drivers/aws/sandbox/sandbox_test.go').matchAll(
      /= "(BAORI_AWS_SANDBOX_\w+)"/gu,
    ),
  ]
    .map((match) => match[1])
    .concat(/SandboxKey = "(\w+)"/u.exec(read('runtime/internal/drivers/aws/guard.go'))?.[1])
    .concat(
      /KeyBaseImage = "(\w+)"/u.exec(read('runtime/internal/drivers/aws/driver/driver.go'))?.[1],
    )
  const inputs = await inputsFor(base)
  const write = setup.planSetup(inputs).find((step) => step.kind === 'write-env')
  assert.deepEqual(Object.keys(write?.values ?? {}).sort(), keys.sort())
  assert.ok(relative(root, write?.path ?? '').startsWith('..'))
  const values = Object.values(write?.values ?? {}).join('\n')
  assert.doesNotMatch(values, /cosign\.key|PASSWORD|SECRET_ACCESS|SESSION_TOKEN|ecrPassword/iu)
  await assert.rejects(
    inputsFor([...base, '--env-file', join(root, 'env')]),
    /inside the repository/u,
  )
  assert.match(
    setup.closing(inputs),
    new RegExp(
      `${inputs.envFile}[\\s\\S]*set -a; \\. ${inputs.envFile}[\\s\\S]*6 to 9 minutes`,
      'u',
    ),
  )
})

void test('AC-10: the env file is written readable by its owner only', () => {
  const folder = mkdtempSync(join(tmpdir(), 'baori-sandbox-env-'))
  try {
    const path = join(folder, 'nested', 'env')
    writeEnv(path, {
      BAORI_AWS_SANDBOX_ACCOUNT: ACCOUNT,
      BAORI_AWS_SANDBOX_IMAGE: 'repo@sha256:ab',
    })
    assert.equal(statSync(path).mode & 0o777, 0o600)
    assert.equal(
      readFileSync(path, 'utf8'),
      `BAORI_AWS_SANDBOX_ACCOUNT=${ACCOUNT}\nBAORI_AWS_SANDBOX_IMAGE=repo@sha256:ab\n`,
    )
  } finally {
    rmSync(folder, { recursive: true, force: true })
  }
})

void test('AC-19: the key pair sits outside the repository and sign-blob signs offline', async () => {
  const inputs = await inputsFor(base)
  const plan = setup.planSetup(inputs)
  const generate = plan.find((step) => step.argv?.[1] === 'generate-key-pair')
  assert.ok(
    relative(root, flag(generate ?? { resource: '' }, '--output-key-prefix') ?? '').startsWith(
      '..',
    ),
  )
  const sign = plan.find((step) => step.argv?.[1] === 'sign-blob')
  for (const offline of ['--use-signing-config=false', '--tlog-upload=false']) {
    assert.ok(sign?.argv?.includes(offline) === true, `AC-19 sign-blob lacks ${offline}`)
  }
  const write = plan.find((step) => step.kind === 'write-env')
  const paths = Object.values(write?.values ?? {})
  for (const file of ['payload.json', 'payload.bundle', 'cosign.pub']) {
    assert.ok(paths.includes(join(inputs.keyDir, file)), `AC-19 the env file lacks ${file}`)
  }
  assert.ok(!paths.some((path) => path.endsWith('cosign.key')))
})

void test('AC-4: a cost allocation tag AWS has not seen yet is warned about, saying the budget matches nothing', async () => {
  const plan = await planned()
  const activate = plan.find((step) => step.argv?.[2] === 'update-cost-allocation-tags-status')
  assert.ok(activate !== undefined, 'AC-4 the plan does not activate the cost allocation tag')
  const after = { resource: 'next', argv: ['aws', 'sts', 'get-caller-identity'] }
  const logged: string[] = []
  const ran: string[] = []
  const runner = (argv: string[]): object => {
    ran.push(argv[2] ?? '')
    return argv[1] === 'ce'
      ? {
          status: 254,
          stdout: '',
          stderr: 'An error occurred (ValidationException): Tag keys not found',
        }
      : { status: 0, stdout: '', stderr: '' }
  }
  const run = execute as unknown as (
    steps: Step[],
    deps: { runner: (argv: string[]) => object; kinds: object; log: (line: string) => void },
  ) => void
  run([activate, after], { runner, kinds: {}, log: (line) => logged.push(line) })
  assert.deepEqual(ran, ['update-cost-allocation-tags-status', 'get-caller-identity'])
  const warning = logged.find((line) => line.startsWith('WARNING: '))
  assert.match(warning ?? '', /cost allocation tag baori:sandbox: .*Tag keys not found/u)
  assert.match(warning ?? '', /budget's tag filter matches nothing/u)
  const refused = (argv: string[]): object => ({
    status: 254,
    stdout: '',
    stderr: `${argv[2] ?? ''} AccessDenied`,
  })
  assert.throws(() => {
    run([after], { runner: refused, kinds: {}, log: () => undefined })
  }, /AccessDenied/u)
})

// @obligation AC-37
void test('AC-37: setup signs the payload into a cosign bundle offline, the file the sandbox tests and baori deploy read', async () => {
  const inputs = await inputsFor(base)
  const plan = setup.planSetup(inputs)
  const sign = plan.find((step) => step.argv?.[1] === 'sign-blob')
  const bundle = join(inputs.keyDir, 'payload.bundle')
  assert.equal(flag(sign ?? { resource: '' }, '--bundle'), bundle)
  assert.ok(
    sign?.argv?.includes('--output-signature') === false,
    'sign-blob still writes a bare signature',
  )
  for (const offline of ['--use-signing-config=false', '--tlog-upload=false']) {
    assert.ok(sign.argv.includes(offline), `sign-blob lacks ${offline}`)
  }
  const write = plan.find((step) => step.kind === 'write-env')
  assert.equal(write?.values?.BAORI_AWS_SANDBOX_SIGNATURE, bundle)
})
