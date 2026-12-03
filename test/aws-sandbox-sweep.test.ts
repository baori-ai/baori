// @obligation AC-43
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

import type { Inputs, Step } from './aws-sandbox/harness.js'
import { ACCOUNT, flag, inputsFor, listOf, load, root, statements } from './aws-sandbox/harness.js'

interface Seen {
  listing: { ResourceARN: string; Tags: { Key: string; Value: string }[] }[]
  live: Set<string>
  created: Map<string, number>
  now: number
  logGroups: { logGroupName: string; retentionInDays?: number }[]
}

const { planSweep } = await load<{ planSweep: (inputs: Inputs, seen: Seen) => Step[] }>(
  'aws-sandbox/sweep.mjs',
)
const { planTeardown, LEFT } = await load<{
  planTeardown: (inputs: Inputs, state: { ownsProvider: boolean }) => Step[]
  LEFT: string
}>('aws-sandbox/teardown.mjs')
const { planSetup } = await load<{ planSetup: (inputs: Inputs) => Step[] }>('aws-sandbox/setup.mjs')
const { call } = await load<{
  call: (runner: () => object, argv: string[], options: object) => string | null
}>('aws-sandbox/execute.mjs')
const { sweeperPolicy } = await load<{ sweeperPolicy: (inputs: Inputs) => string }>(
  'aws-sandbox/policies.mjs',
)
const names = await load<Record<string, string>>('aws-sandbox/names.mjs')

const NOW = Date.parse('2026-11-24T12:00:00Z')
const HOUR = 3_600_000
const sandbox = { Key: 'baori:sandbox', Value: 'nightly' }
const of = (environment: string): { Key: string; Value: string }[] => [
  sandbox,
  { Key: 'baori:environment', Value: environment },
]
const pieces = (environment: string, tags = of(environment)): Seen['listing'] => [
  { ResourceARN: `arn:aws:dynamodb:eu-west-3:${ACCOUNT}:table/${environment}-desk`, Tags: tags },
  { ResourceARN: `arn:aws:s3:::${environment}-${ACCOUNT}`, Tags: tags },
  {
    ResourceARN: `arn:aws:secretsmanager:eu-west-3:${ACCOUNT}:secret:baori/${environment}/key-AbCdEf`,
    Tags: tags,
  },
]
const seenWith = (listing: Seen['listing'], created: number): Seen => ({
  listing,
  live: new Set(['baori-live-env']),
  created: new Map(listing.map((one) => [one.ResourceARN, created])),
  now: NOW,
  logGroups: [],
})
const sweepInputs = (extra: string[] = []): Promise<Inputs> =>
  inputsFor(['sweep', '--account', ACCOUNT, ...extra])
const targets = (plan: Step[]): string[] =>
  plan.map(
    (step) =>
      step.bucket ??
      flag(step, '--table-name') ??
      flag(step, '--bucket') ??
      flag(step, '--secret-id') ??
      '',
  )

void test('AC-11: teardown deletes everything setup creates, in dependency order, budget last', async () => {
  const inputs = await inputsFor([
    'teardown',
    '--account',
    ACCOUNT,
    '--github-repo',
    'baori-ai/baori',
  ])
  const plan = planTeardown(inputs, { ownsProvider: true })
  const at = (sub: string, name?: string): number =>
    plan.findIndex(
      (step) => step.argv?.[2] === sub && (name === undefined || step.argv.includes(name)),
    )
  const made = planSetup({ ...inputs, command: 'setup' }).filter((step) =>
    (step.argv?.[2] ?? '').startsWith('create-'),
  )
  for (const create of made) {
    const name =
      flag(create, '--role-name') ??
      flag(create, '--user-name') ??
      flag(create, '--repository-name')
    const target =
      name ?? flag(create, '--db-cluster-identifier') ?? flag(create, '--policy-name') ?? 'budget'
    assert.ok(
      plan.some(
        (step) => step.resource.includes(target) && (step.argv?.[2] ?? '').includes('delete'),
      ),
      `AC-11 ${target} is never deleted`,
    )
  }
  assert.ok(at('delete-db-instance') < at('delete-db-cluster'))
  assert.ok(at('detach-role-policy', 'sandbox-deployer') < at('delete-role', 'sandbox-deployer'))
  assert.ok(at('detach-role-policy', 'sandbox-sweeper') < at('delete-role', 'sandbox-sweeper'))
  assert.ok(
    at('detach-user-policy') < at('delete-user') &&
      at('delete-role', 'baori-runtime-eu-west-3') >= 0,
  )
  assert.equal(plan.at(-1)?.argv?.[2], 'delete-budget')
  assert.ok(plan.every((step) => step.missingOk === true))
  assert.ok(at('delete-open-id-connect-provider') >= 0)
  assert.equal(
    planTeardown(inputs, { ownsProvider: false }).some((step) => step.resource === 'OIDC provider'),
    false,
  )
  assert.match(LEFT, /sweep/u)
})

void test('AC-11: a not-found answer is success on teardown, any other error names the resource', () => {
  const answer = (stderr: string) => () => ({ status: 254, stdout: '', stderr })
  const options = { resource: 'role sandbox-deployer', missingOk: true }
  assert.equal(
    call(answer('An error occurred (NoSuchEntity) when calling DeleteRole'), ['aws'], options),
    null,
  )
  assert.throws(
    () => call(answer('An error occurred (AccessDenied)'), ['aws'], options),
    /role sandbox-deployer: .*AccessDenied/u,
  )
})

void test('AC-12: sweep deletes only the finished tagged baori- environment, bucket emptied first', async () => {
  const listing = [
    ...pieces('baori-done-env'),
    ...pieces('baori-live-env'),
    { ResourceARN: `arn:aws:dynamodb:eu-west-3:${ACCOUNT}:table/baori-untagged-desk`, Tags: [] },
    ...pieces('other-env'),
    { ResourceARN: `arn:aws:s3:::baori-sandbox-lifecycle-${ACCOUNT}`, Tags: [sandbox] },
    {
      ResourceARN: `arn:aws:dynamodb:eu-west-3:${ACCOUNT}:table/baori-sandbox-ttl`,
      Tags: [sandbox],
    },
  ]
  const plan = planSweep(await sweepInputs(), seenWith(listing, NOW - 2 * HOUR))
  const bucket = `baori-done-env-${ACCOUNT}`
  const secret = `arn:aws:secretsmanager:eu-west-3:${ACCOUNT}:secret:baori/baori-done-env/key-AbCdEf`
  assert.deepEqual(targets(plan), ['baori-done-env-desk', bucket, bucket, secret])
  assert.equal(plan[1]?.kind, 'empty-bucket')
  assert.equal(plan[2]?.argv?.[2], 'delete-bucket')
  assert.ok(plan[3]?.argv?.includes('--force-delete-without-recovery') === true)
  assert.deepEqual(planSweep(await sweepInputs(), seenWith([], NOW)), [])
})

void test('AC-13: an environment younger than --min-age is kept, and --min-age 0 takes it', async () => {
  const young = seenWith(pieces('baori-done-env'), NOW - 10 * 60_000)
  assert.deepEqual(planSweep(await sweepInputs(), young), [])
  assert.equal(planSweep(await sweepInputs(['--min-age', '0']), young).length, 4)
  assert.equal(planSweep(await sweepInputs(['--min-age', '5m']), young).length, 4)
})

void test('AC-14: log groups are never deleted, only given a retention when they have none', async () => {
  const seen = {
    ...seenWith([], NOW),
    logGroups: [
      { logGroupName: '/aws/lambda/baori-a' },
      { logGroupName: '/aws/lambda/baori-b', retentionInDays: 14 },
      { logGroupName: '/aws/lambda/other' },
    ],
  }
  const plan = planSweep(await sweepInputs(), seen)
  assert.deepEqual(
    plan.map((step) => [
      step.argv?.[2],
      flag(step, '--log-group-name'),
      flag(step, '--retention-in-days'),
    ]),
    [['put-retention-policy', '/aws/lambda/baori-a', '3']],
  )
  const week = planSweep(await sweepInputs(['--log-retention-days', '7']), seen)
  assert.equal(flag(week[0] ?? { resource: '' }, '--retention-in-days'), '7')
  assert.ok(!plan.some((step) => step.argv?.[2] === 'delete-log-group'))
})

void test('AC-15: the sweeper policy holds no IAM, RDS, ECR or Lambda write and deletes only baori- data', async () => {
  for (const statement of statements(sweeperPolicy(await sweepInputs()))) {
    const actions = listOf(statement.Action)
    const resources = listOf(statement.Resource)
    for (const action of actions) {
      assert.doesNotMatch(action, /^(iam|rds|ecr):/u, `AC-15 ${action}`)
      if (action.startsWith('lambda:')) assert.equal(action, 'lambda:GetFunction')
      if (action === 'logs:DescribeLogGroups') {
        assert.deepEqual(resources, [`arn:aws:logs:eu-west-3:${ACCOUNT}:log-group:*`])
        assert.deepEqual(actions, ['logs:DescribeLogGroups'], 'AC-15 the log listing is read only')
      } else if (action.startsWith('logs:')) {
        assert.equal(action, 'logs:PutRetentionPolicy')
        assert.ok(resources.every((r) => r.includes(':log-group:/aws/lambda/baori-*')))
      }
    }
    if (!actions.some((action) => action.includes('Delete'))) continue
    assert.ok(
      resources.every((r) =>
        /:table\/baori-\*$|^arn:aws:s3:::baori-\*(\/\*)?$|:secret:baori\/\*$/u.test(r),
      ),
      String(resources),
    )
    if (actions.some((action) => /^(dynamodb|secretsmanager):/u.test(action))) {
      assert.deepEqual(statement.Condition, {
        StringEquals: { 'aws:ResourceTag/baori:sandbox': 'nightly' },
      })
    }
  }
})

void test("AC-16: the tag keys and prefixes the sweeper matches are the Go driver's own", () => {
  const driver = readFileSync(join(root, 'runtime/internal/drivers/aws/driver/driver.go'), 'utf8')
  const common = readFileSync(
    join(root, 'runtime/internal/drivers/drivercommon/drivercommon.go'),
    'utf8',
  )
  assert.equal(/TagEnvironment = "([^"]+)"/u.exec(common)?.[1], names.ENVIRONMENT_TAG)
  assert.equal(/envPrefix\s*= "([^"]+)"/u.exec(common)?.[1], names.PREFIX ?? '')
  assert.match(
    driver,
    new RegExp(`secrets\\(\\) string  \\{ return "${names.SECRET_PREFIX ?? ''}" \\+ n\\.env`, 'u'),
  )
  const setup = readFileSync(join(root, 'runtime/internal/drivers/aws/driver/setup.go'), 'utf8')
  assert.ok(setup.includes(`log-group:${names.LOG_PREFIX ?? ''}*`))
})

void test('AC-12: emptying a bucket deletes its object versions and delete markers before the bucket goes', async () => {
  const { kindsFor } = await load<{
    kindsFor: (
      inputs: Inputs,
    ) => Record<string, (step: Step, runner: (argv: string[]) => object) => void>
  }>('aws-sandbox/kinds.mjs')
  const pages = [
    { Versions: [{ Key: 'a', VersionId: '1' }], DeleteMarkers: [{ Key: 'a', VersionId: '2' }] },
    {},
  ]
  const deleted: string[] = []
  const runner = (argv: string[]): object => {
    if (argv[2] === 'delete-objects') deleted.push(argv[argv.indexOf('--delete') + 1] ?? '')
    const page = argv[2] === 'list-object-versions' ? pages.shift() : {}
    return { status: 0, stdout: JSON.stringify(page), stderr: '' }
  }
  const empty = kindsFor(await sweepInputs())['empty-bucket']
  empty?.({ resource: 'bucket b', kind: 'empty-bucket', bucket: 'baori-done-env-1' }, runner)
  assert.deepEqual(
    deleted.map((batch) => JSON.parse(batch) as unknown),
    [
      {
        Objects: [
          { Key: 'a', VersionId: '1' },
          { Key: 'a', VersionId: '2' },
        ],
        Quiet: true,
      },
    ],
  )
})
