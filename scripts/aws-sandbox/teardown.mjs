// The teardown plan: every resource setup made, deleted in dependency order, with a not-found answer counted as done so
// a second teardown changes nothing. The environment data the sandbox tests leave is the sweeper's, not teardown's.
import {
  A6_TABLE,
  BUDGET,
  CLUSTER,
  DEPLOYER,
  INSTANCE,
  OPERATOR,
  POLICIES,
  REPOSITORY,
  SANDBOX_PREFIX,
  SWEEPER,
  a5Bucket,
  locationRoles,
  policyArn,
  providerArn,
} from './names.mjs'
import { aws } from './setup-iam.mjs'

const gone = (resource, argv) => ({ resource, argv, missingOk: true })

const auroraSteps = (inputs) => {
  const instance = ['--db-instance-identifier', INSTANCE]
  const cluster = ['--db-cluster-identifier', CLUSTER]
  return [
    gone(
      `Aurora instance ${INSTANCE}`,
      aws(inputs, 'rds', 'delete-db-instance', ...instance, '--skip-final-snapshot'),
    ),
    gone(
      `Aurora instance ${INSTANCE}`,
      aws(inputs, 'rds', 'wait', 'db-instance-deleted', ...instance),
    ),
    gone(
      `Aurora cluster ${CLUSTER}`,
      aws(inputs, 'rds', 'delete-db-cluster', ...cluster, '--skip-final-snapshot'),
    ),
    gone(`Aurora cluster ${CLUSTER}`, aws(inputs, 'rds', 'wait', 'db-cluster-deleted', ...cluster)),
  ]
}

const repositorySteps = (inputs) => [
  gone(
    `ECR repository ${REPOSITORY}`,
    aws(inputs, 'ecr', 'delete-repository', '--repository-name', REPOSITORY, '--force'),
  ),
]

/** The two location roles the tests' CreateLocation made, each with its inline policy of the same name. */
const locationSteps = (inputs) =>
  locationRoles(inputs.region).flatMap((role) => [
    gone(
      `role ${role} policy ${role}`,
      aws(inputs, 'iam', 'delete-role-policy', '--role-name', role, '--policy-name', role),
    ),
    gone(`role ${role}`, aws(inputs, 'iam', 'delete-role', '--role-name', role)),
  ])

/** The A5 bucket and the A6 table: fixtures the tests made with the sandbox tag and no environment. */
const fixtureSteps = (inputs) => {
  const bucket = a5Bucket(inputs.account)
  return [
    { resource: `bucket ${bucket}`, kind: 'empty-bucket', bucket, missingOk: true },
    gone(`bucket ${bucket}`, aws(inputs, 's3api', 'delete-bucket', '--bucket', bucket)),
    gone(`table ${A6_TABLE}`, aws(inputs, 'dynamodb', 'delete-table', '--table-name', A6_TABLE)),
  ]
}

const detach = (inputs, role, name) =>
  gone(
    `role ${role} policy ${name}`,
    aws(
      inputs,
      'iam',
      'detach-role-policy',
      '--role-name',
      role,
      '--policy-arn',
      policyArn(inputs.account, name),
    ),
  )

/** Policies come off before a role or the user is deleted, then the policies go. */
const identitySteps = (inputs) => {
  const operator = policyArn(inputs.account, POLICIES.operator)
  return [
    detach(inputs, DEPLOYER, POLICIES.needed),
    detach(inputs, DEPLOYER, POLICIES.harness),
    detach(inputs, SWEEPER, POLICIES.sweeper),
    gone(`role ${DEPLOYER}`, aws(inputs, 'iam', 'delete-role', '--role-name', DEPLOYER)),
    gone(`role ${SWEEPER}`, aws(inputs, 'iam', 'delete-role', '--role-name', SWEEPER)),
    gone(
      `user ${OPERATOR} policy`,
      aws(inputs, 'iam', 'detach-user-policy', '--user-name', OPERATOR, '--policy-arn', operator),
    ),
    { resource: `user ${OPERATOR}`, kind: 'clear-user', user: OPERATOR, missingOk: true },
    gone(`user ${OPERATOR}`, aws(inputs, 'iam', 'delete-user', '--user-name', OPERATOR)),
    {
      resource: 'unassigned virtual MFA devices the sandbox left',
      kind: 'clear-unassigned-mfa',
      prefix: SANDBOX_PREFIX,
      missingOk: true,
    },
    ...Object.values(POLICIES).flatMap((name) => {
      const arn = policyArn(inputs.account, name)
      return [
        { resource: `policy ${name}`, kind: 'prune-policy-versions', arn, missingOk: true },
        gone(`policy ${name}`, aws(inputs, 'iam', 'delete-policy', '--policy-arn', arn)),
      ]
    }),
  ]
}

/** Every delete teardown makes, the OIDC provider only when setup made it and the budget last. */
export const planTeardown = (inputs, state = { ownsProvider: false }) => [
  ...auroraSteps(inputs),
  ...repositorySteps(inputs),
  ...locationSteps(inputs),
  ...fixtureSteps(inputs),
  ...identitySteps(inputs),
  ...(state.ownsProvider
    ? [
        gone(
          'OIDC provider',
          aws(
            inputs,
            'iam',
            'delete-open-id-connect-provider',
            '--open-id-connect-provider-arn',
            providerArn(inputs.account),
          ),
        ),
      ]
    : []),
  gone(`budget ${BUDGET}`, [
    'aws',
    'budgets',
    'delete-budget',
    '--account-id',
    inputs.account,
    '--budget-name',
    BUDGET,
    '--region',
    'us-east-1',
  ]),
]

/** What teardown says it left: the environment data, which only the sweeper deletes. */
export const LEFT =
  'Left in place: the environment data the tests kept (baori- tables and buckets, baori/ secrets, /aws/lambda/baori- ' +
  'log groups). Run sweep before teardown, since teardown removes the sweeper role.'
