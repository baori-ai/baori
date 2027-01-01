// The policy documents the sandbox setup writes, besides the customer's scoped policy that go run ./cmd/awspolicy
// prints: the operator's, the two roles' trust, the harness-only policy and the sweeper's.
import {
  DEPLOYER,
  GITHUB_HOST,
  LOG_PREFIX,
  OPERATOR,
  PREFIX,
  SECRET_PREFIX,
  STS,
  SWEEPER,
  TAG_KEY,
  TAG_VALUE,
  clusterArn,
  providerArn,
  roleArn,
  userArn,
} from './names.mjs'

const VERSION = '2012-10-17'
const document = (...statements) => JSON.stringify({ Version: VERSION, Statement: statements })
const allow = (Sid, Action, Resource) => ({ Sid, Effect: 'Allow', Action, Resource })
const when = (statement, Condition) => ({ ...statement, Condition })
const withMfa = { Bool: { 'aws:MultiFactorAuthPresent': 'true' } }
const tagged = { StringEquals: { [`aws:ResourceTag/${TAG_KEY}`]: TAG_VALUE } }

/** The operator may only assume the two sandbox roles, and only signed in with MFA. */
export const operatorPolicy = (account) =>
  document(
    when(
      allow('AssumeSandboxRoles', 'sts:AssumeRole', [
        roleArn(account, DEPLOYER),
        roleArn(account, SWEEPER),
      ]),
      withMfa,
    ),
  )

/** The trust of both sandbox roles: the operator with MFA and, with a repository, its main branch through OIDC. */
export const trustPolicy = (account, githubRepo) => {
  const operator = {
    Sid: 'Operator',
    Effect: 'Allow',
    Principal: { AWS: userArn(account, OPERATOR) },
    Action: 'sts:AssumeRole',
    Condition: withMfa,
  }
  if (githubRepo === undefined) return document(operator)
  const github = {
    Sid: 'GitHubMain',
    Effect: 'Allow',
    Principal: { Federated: providerArn(account) },
    Action: 'sts:AssumeRoleWithWebIdentity',
    Condition: {
      StringEquals: {
        [`${GITHUB_HOST}:aud`]: STS,
        [`${GITHUB_HOST}:sub`]: `repo:${githubRepo}:ref:refs/heads/main`,
      },
    },
  }
  return document(operator, github)
}

/** What the measures over many samples read: the starts in the functions' logs and the objects of the lifecycle bucket. */
const measureRights = ({ region, account }) => [
  allow(
    'FunctionStarts',
    'logs:FilterLogEvents',
    `arn:aws:logs:${region}:${account}:log-group:${LOG_PREFIX}*`,
  ),
  allow(
    'LifecycleObjects',
    ['s3:PutObject', 's3:GetObject'],
    `arn:aws:s3:::${PREFIX}sandbox-lifecycle-${account}/*`,
  ),
]

/** The rights only the test harness needs: the one cluster's Data API, its one secret, the account settings and the
 * function addresses of the baori- functions, and the item rights and table delete the front desk suite uses on its
 * baori-sandbox-desk-* tables only. The measures add their own. */
export const harnessPolicy = (inputs, secretArn) =>
  document(
    allow(
      'ClusterDataApi',
      [
        'rds-data:ExecuteStatement',
        'rds-data:BatchExecuteStatement',
        'rds-data:BeginTransaction',
        'rds-data:CommitTransaction',
        'rds-data:RollbackTransaction',
      ],
      clusterArn(inputs),
    ),
    allow('ClusterSecret', 'secretsmanager:GetSecretValue', secretArn),
    allow('AccountSettings', 'lambda:GetAccountSettings', '*'),
    allow(
      'FunctionAddress',
      ['lambda:InvokeFunctionUrl', 'lambda:GetProvisionedConcurrencyConfig'],
      `arn:aws:lambda:${inputs.region}:${inputs.account}:function:${PREFIX}*`,
    ),
    ...measureRights(inputs),
    allow(
      'SandboxDeskItems',
      ['dynamodb:PutItem', 'dynamodb:GetItem', 'dynamodb:UpdateItem', 'dynamodb:DeleteTable'],
      `arn:aws:dynamodb:${inputs.region}:${inputs.account}:table/${PREFIX}sandbox-desk-*`,
    ),
  )

/**
 * The sweeper's rights: read the sandbox tag and whether a function is there, read when an environment's data was
 * made, delete baori- tables, buckets and baori/ secrets (by the sandbox tag where the service checks it) and set the
 * retention of the baori- log groups. Listing log groups is read-only on every group in the account and region, as
 * logs:DescribeLogGroups is authorised on the account's groups, not on the prefix asked for. No IAM, RDS, ECR or
 * Lambda write.
 */
export const sweeperPolicy = ({ account, region }) => {
  const scope = `${region}:${account}`
  const tables = `arn:aws:dynamodb:${scope}:table/${PREFIX}*`
  const secrets = `arn:aws:secretsmanager:${scope}:secret:${SECRET_PREFIX}*`
  const buckets = `arn:aws:s3:::${PREFIX}*`
  const groups = `arn:aws:logs:${scope}:log-group:${LOG_PREFIX}*`
  return document(
    allow('ReadTags', 'tag:GetResources', '*'),
    allow('ReadFunctions', 'lambda:GetFunction', `arn:aws:lambda:${scope}:function:${PREFIX}*`),
    allow('ReadBuckets', 's3:ListAllMyBuckets', '*'),
    allow(
      'ReadData',
      ['dynamodb:DescribeTable', 'secretsmanager:DescribeSecret'],
      [tables, secrets],
    ),
    when(allow('DeleteTables', 'dynamodb:DeleteTable', tables), tagged),
    when(allow('DeleteSecrets', 'secretsmanager:DeleteSecret', secrets), tagged),
    allow('EmptyBuckets', ['s3:ListBucketVersions', 's3:DeleteBucket'], buckets),
    allow('DeleteObjects', ['s3:DeleteObject', 's3:DeleteObjectVersion'], `${buckets}/*`),
    allow('ListLogGroups', 'logs:DescribeLogGroups', `arn:aws:logs:${scope}:log-group:*`),
    allow('LogRetention', 'logs:PutRetentionPolicy', [groups, `${groups}:*`]),
  )
}

/** The budget: 30 USD a month on the sandbox tag, an alert and never a stop. */
export const budget = (name) =>
  JSON.stringify({
    BudgetName: name,
    BudgetLimit: { Amount: '30', Unit: 'USD' },
    TimeUnit: 'MONTHLY',
    BudgetType: 'COST',
    CostFilters: { TagKeyValue: [`user:${TAG_KEY}$${TAG_VALUE}`] },
  })

/** The budget's two alerts, at 80 % of the actual cost and 100 % of the forecast, to the address given at setup. */
export const budgetAlerts = (email) =>
  JSON.stringify(
    [
      ['ACTUAL', 80],
      ['FORECASTED', 100],
    ].map(([NotificationType, Threshold]) => ({
      Notification: {
        NotificationType,
        ComparisonOperator: 'GREATER_THAN',
        Threshold,
        ThresholdType: 'PERCENTAGE',
      },
      Subscribers: [{ SubscriptionType: 'EMAIL', Address: email }],
    })),
  )
