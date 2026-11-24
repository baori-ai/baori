// The read-only calls a confirmed run makes before it plans: what setup finds already there, whether teardown owns the
// OIDC provider, and what sweep sees tagged. Every one goes through the runner seam.
import {
  BUDGET,
  CLUSTER,
  DEPLOYER,
  INSTANCE,
  LOG_PREFIX,
  OPERATOR,
  POLICIES,
  REPOSITORY,
  SWEEPER,
  TAG_KEY,
  TAG_VALUE,
  policyArn,
  providerArn,
} from './names.mjs'
import { call, exists } from './execute.mjs'
import { environmentsOf } from './sweep.mjs'

const json = (text) => (text === null || text.trim() === '' ? {} : JSON.parse(text))

const setupReads = (inputs) => {
  const region = ['--region', inputs.region]
  const read = (...args) => ['aws', ...args, ...region]
  return {
    user: read('iam', 'get-user', '--user-name', OPERATOR),
    ...Object.fromEntries(
      Object.values(POLICIES).map((name) => [
        `policy:${name}`,
        read('iam', 'get-policy', '--policy-arn', policyArn(inputs.account, name)),
      ]),
    ),
    [`role:${DEPLOYER}`]: read('iam', 'get-role', '--role-name', DEPLOYER),
    [`role:${SWEEPER}`]: read('iam', 'get-role', '--role-name', SWEEPER),
    provider: read(
      'iam',
      'get-open-id-connect-provider',
      '--open-id-connect-provider-arn',
      providerArn(inputs.account),
    ),
    repository: read('ecr', 'describe-repositories', '--repository-names', REPOSITORY),
    image: read(
      'ecr',
      'describe-images',
      '--repository-name',
      REPOSITORY,
      '--image-ids',
      `imageTag=${inputs.imageTag}`,
    ),
    cluster: read('rds', 'describe-db-clusters', '--db-cluster-identifier', CLUSTER),
    instance: read('rds', 'describe-db-instances', '--db-instance-identifier', INSTANCE),
  }
}

const budgetRead = (inputs) =>
  ['aws', 'budgets', 'describe-budget', '--account-id', inputs.account].concat([
    '--budget-name',
    BUDGET,
    '--region',
    'us-east-1',
  ])

/** What setup finds already there, so a re-run after a partial failure creates nothing twice. */
export const discoverSetup = (inputs, { runner, fileExists, privateKey }) => {
  const found = new Set()
  const reads = { ...setupReads(inputs), budget: budgetRead(inputs) }
  for (const [key, argv] of Object.entries(reads)) {
    if (exists(runner, argv)) found.add(key)
  }
  if (fileExists(privateKey)) found.add('keypair')
  return { exists: found }
}

/** Aurora needs the region's default VPC; setup stops with one line when there is none and no cluster yet. */
export const defaultVpc = (inputs, runner) => {
  const filter = [
    '--filters',
    'Name=isDefault,Values=true',
    '--query',
    'Vpcs[0].VpcId',
    '--output',
    'text',
  ]
  const vpc = call(runner, [
    'aws',
    'ec2',
    'describe-vpcs',
    ...filter,
    '--region',
    inputs.region,
  ]).trim()
  return vpc !== '' && vpc !== 'None'
}

/** Teardown deletes the OIDC provider only when it carries the sandbox tag, the mark that setup made it. */
export const discoverTeardown = (inputs, runner) => {
  const argv = [
    'aws',
    'iam',
    'list-open-id-connect-provider-tags',
    '--open-id-connect-provider-arn',
  ]
  const read = call(
    runner,
    [...argv, providerArn(inputs.account), '--output', 'json', '--region', inputs.region],
    {
      missingOk: true,
    },
  )
  const tags = json(read).Tags ?? []
  return { ownsProvider: tags.some((tag) => tag.Key === TAG_KEY && tag.Value === TAG_VALUE) }
}

const createdTimes = (inputs, runner, pieces) => {
  const region = ['--region', inputs.region, '--output', 'json']
  const created = new Map()
  const buckets = json(call(runner, ['aws', 's3api', 'list-buckets', ...region])).Buckets ?? []
  for (const bucket of buckets)
    created.set(`arn:aws:s3:::${bucket.Name}`, Date.parse(bucket.CreationDate))
  for (const piece of pieces.filter((one) => one.kind !== 'bucket')) {
    const argv =
      piece.kind === 'table'
        ? ['aws', 'dynamodb', 'describe-table', '--table-name', piece.name, ...region]
        : ['aws', 'secretsmanager', 'describe-secret', '--secret-id', piece.arn, ...region]
    const read = json(call(runner, argv, { missingOk: true }))
    const time = read.Table?.CreationDateTime ?? read.CreatedDate
    if (time !== undefined)
      created.set(piece.arn, typeof time === 'number' ? time * 1000 : Date.parse(time))
  }
  return created
}

/** What sweep sees: the tagged listing, which environments still have a function, creation times and log groups. */
export const discoverSweep = (inputs, { runner, now }) => {
  const region = ['--region', inputs.region, '--output', 'json']
  const tagged = ['--tag-filters', `Key=${TAG_KEY},Values=${TAG_VALUE}`]
  const listing =
    json(call(runner, ['aws', 'resourcegroupstaggingapi', 'get-resources', ...tagged, ...region]))
      .ResourceTagMappingList ?? []
  const live = new Set()
  const finished = []
  for (const [environment, pieces] of environmentsOf(listing)) {
    if (
      exists(runner, ['aws', 'lambda', 'get-function', '--function-name', environment, ...region])
    ) {
      live.add(environment)
    } else finished.push(...pieces)
  }
  const created = finished.length === 0 ? new Map() : createdTimes(inputs, runner, finished)
  const groups = [
    'aws',
    'logs',
    'describe-log-groups',
    '--log-group-name-prefix',
    LOG_PREFIX,
    ...region,
  ]
  const logGroups = json(call(runner, groups)).logGroups ?? []
  return { listing, live, created, now, logGroups }
}
