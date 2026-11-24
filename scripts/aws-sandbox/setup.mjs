// The setup plan: the identities, an Aurora Serverless v2 cluster that pauses, an immutable ECR repository holding the
// amd64 runtime image, its offline cosign signature, the 30 USD budget and the env file the sandbox tests read.
import { BUDGET, CLUSTER, ENV_KEYS, INSTANCE, TAG_KEY, clusterArn, tagArg } from './names.mjs'
import { budget, budgetAlerts } from './policies.mjs'
import {
  aws,
  deployerSteps,
  harnessSteps,
  operatorSteps,
  providerSteps,
  sweeperSteps,
} from './setup-iam.mjs'
import {
  imageRef,
  imageSteps,
  keyFiles,
  repositorySteps,
  signingSteps,
  unless,
} from './setup-image.mjs'

const AURORA = ['--engine', 'aurora-postgresql']
const SCALING = 'MinCapacity=0,MaxCapacity=2,SecondsUntilAutoPause=300'

const createCluster = (inputs) => [
  ...['rds', 'create-db-cluster', '--db-cluster-identifier', CLUSTER, ...AURORA],
  ...['--engine-version', inputs.engineVersion, '--master-username', 'baori'],
  ...['--manage-master-user-password', '--serverless-v2-scaling-configuration', SCALING],
  ...['--enable-http-endpoint', '--storage-encrypted', '--tags', tagArg],
]

const createInstance = [
  ...['rds', 'create-db-instance', '--db-instance-identifier', INSTANCE],
  ...['--db-cluster-identifier', CLUSTER, ...AURORA, '--db-instance-class', 'db.serverless'],
  ...['--tags', tagArg],
]

/** The cluster and its one instance unless there. */
const clusterSteps = (inputs, state) => [
  ...unless(state, 'cluster', [
    { resource: `Aurora cluster ${CLUSTER}`, argv: aws(inputs, ...createCluster(inputs)) },
  ]),
  ...unless(state, 'instance', [
    { resource: `Aurora instance ${INSTANCE}`, argv: aws(inputs, ...createInstance) },
  ]),
]

const WAIT = ['rds', 'wait', 'db-instance-available', '--db-instance-identifier', INSTANCE]
const SECRET = ['rds', 'describe-db-clusters', '--db-cluster-identifier', CLUSTER].concat([
  '--query',
  'DBClusters[0].MasterUserSecret.SecretArn',
  '--output',
  'text',
])
const TAG_SECRET = [
  'secretsmanager',
  'tag-resource',
  '--secret-id',
  '{{secretArn}}',
  '--tags',
  tagArg,
]

/** Waits for the instance, then reads the cluster's RDS-managed secret back and tags it. */
const secretSteps = (inputs) => [
  { resource: `Aurora instance ${INSTANCE}`, argv: aws(inputs, ...WAIT) },
  {
    resource: `Aurora cluster ${CLUSTER} secret`,
    argv: aws(inputs, ...SECRET),
    capture: 'secretArn',
  },
  { resource: 'the cluster secret', argv: aws(inputs, ...TAG_SECRET) },
]

/** What setup says when the tag cannot be activated yet, as on a new account where AWS has not seen it. */
const COST_TAG_WARNING =
  `The cost allocation tag ${TAG_KEY} is not active, so the budget's tag filter matches nothing and the budget reads ` +
  'zero until it is. AWS lists a new tag up to 24 hours after a resource carries it: run setup again then, or ' +
  'activate it under Billing, Cost allocation tags.'

const budgetSteps = (inputs, state) => {
  const global = ['--region', 'us-east-1']
  const alerts = ['--notifications-with-subscribers', budgetAlerts(inputs.alertEmail)]
  const activate = ['--cost-allocation-tags-status', `TagKey=${TAG_KEY},Status=Active`]
  return [
    ...unless(state, 'budget', [
      {
        resource: `budget ${BUDGET}`,
        argv: ['aws', 'budgets', 'create-budget', '--account-id', inputs.account].concat([
          '--budget',
          budget(BUDGET),
          ...alerts,
          '--resource-tags',
          tagArg,
          ...global,
        ]),
      },
    ]),
    {
      resource: `cost allocation tag ${TAG_KEY}`,
      argv: ['aws', 'ce', 'update-cost-allocation-tags-status', ...activate, ...global],
      warning: COST_TAG_WARNING,
    },
  ]
}

/** The env file: every setting the sandbox tests read, as ARNs, paths and public values; never a key or a secret. */
const envValues = (inputs) => {
  const files = keyFiles(inputs)
  return {
    [ENV_KEYS.account]: inputs.account,
    [ENV_KEYS.region]: inputs.region,
    [ENV_KEYS.image]: imageRef(inputs),
    [ENV_KEYS.payload]: files.payload,
    [ENV_KEYS.signature]: files.signature,
    [ENV_KEYS.publicKey]: files.publicKey,
    [ENV_KEYS.cluster]: clusterArn(inputs),
    [ENV_KEYS.secret]: '{{secretArn}}',
    [ENV_KEYS.baseImage]: imageRef(inputs),
  }
}

/** Every call setup makes, in order, given what the probe found already there. */
export const planSetup = (inputs, state = { exists: new Set() }) => [
  ...operatorSteps(inputs, state),
  ...providerSteps(inputs, state),
  ...repositorySteps(inputs, state),
  ...deployerSteps(inputs, state),
  ...sweeperSteps(inputs, state),
  ...clusterSteps(inputs, state),
  ...secretSteps(inputs),
  ...harnessSteps(inputs, state),
  ...imageSteps(inputs, state),
  ...signingSteps(inputs, state),
  ...budgetSteps(inputs, state),
  {
    resource: `env file ${inputs.envFile}`,
    kind: 'write-env',
    path: inputs.envFile,
    values: envValues(inputs),
  },
]

/** What setup prints at its end: the env file, how to load it, and the waits. */
export const closing = (inputs) =>
  [
    `The sandbox settings are in ${inputs.envFile} (mode 0600, no secret in it).`,
    `Load them: set -a; . ${inputs.envFile}; set +a   (or: node scripts/aws-sandbox.mjs env)`,
    'Wait 6 to 9 minutes before running the tests: a new IAM right takes that long to reach every service.',
    'The budget only alerts and its tag filter may lag up to 24 hours; Aurora min 0 and auto-pause hold the cost down.',
  ].join('\n')
