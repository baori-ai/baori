// The names the sandbox tooling creates, tags and matches. The tag keys and the baori- and baori/ prefixes are the Go
// driver's own (runtime/internal/drivers/aws/driver/driver.go), pinned by test/aws-sandbox-sweep.test.ts.

/** The tag every resource the sandbox makes or the sandbox tests make carries. */
export const TAG_KEY = 'baori:sandbox'
export const TAG_VALUE = 'nightly'
/** The tag the driver names an environment's resources with: its function's name. */
export const ENVIRONMENT_TAG = 'baori:environment'
/** Every resource the driver makes is named baori-, its secrets sit under baori/. */
export const PREFIX = 'baori-'
export const SECRET_PREFIX = 'baori/'
export const LOG_PREFIX = '/aws/lambda/baori-'

export const DEPLOYER = 'sandbox-deployer'
export const SWEEPER = 'sandbox-sweeper'
export const OPERATOR = 'baori-sandbox-operator'
/** What every name the sandbox gives a resource starts with. */
export const SANDBOX_PREFIX = 'baori-sandbox'
export const POLICIES = {
  needed: 'baori-needed',
  harness: 'baori-sandbox-harness',
  sweeper: 'baori-sandbox-sweeper',
  operator: 'baori-sandbox-operator',
}
export const CLUSTER = 'baori-sandbox'
export const INSTANCE = 'baori-sandbox-1'
export const REPOSITORY = 'baori-sandbox-runtime'
export const BUDGET = 'baori-sandbox-nightly'
export const GITHUB_HOST = 'token.actions.githubusercontent.com'
export const STS = 'sts.amazonaws.com'
/** The A5 bucket and the A6 table the sandbox tests make with the sandbox tag and no environment tag. */
export const a5Bucket = (account) => `baori-sandbox-lifecycle-${account}`
export const A6_TABLE = 'baori-sandbox-ttl'
/** The two roles CreateLocation makes in a region, each with an inline policy of its own name. */
export const locationRoles = (region) => [`baori-runtime-${region}`, `baori-scheduler-${region}`]

export const tagArg = `Key=${TAG_KEY},Value=${TAG_VALUE}`

export const roleArn = (account, name) => `arn:aws:iam::${account}:role/${name}`
export const policyArn = (account, name) => `arn:aws:iam::${account}:policy/${name}`
export const userArn = (account, name) => `arn:aws:iam::${account}:user/${name}`
export const providerArn = (account) => `arn:aws:iam::${account}:oidc-provider/${GITHUB_HOST}`
export const clusterArn = ({ account, region }) =>
  `arn:aws:rds:${region}:${account}:cluster:${CLUSTER}`
export const repositoryArn = ({ account, region }) =>
  `arn:aws:ecr:${region}:${account}:repository/${REPOSITORY}`
export const registry = ({ account, region }) => `${account}.dkr.ecr.${region}.amazonaws.com`
export const repositoryUri = (inputs) => `${registry(inputs)}/${REPOSITORY}`

/** The settings the sandbox tests read, named as the Go sources name them. */
export const ENV_KEYS = {
  account: 'BAORI_AWS_SANDBOX_ACCOUNT',
  region: 'BAORI_AWS_SANDBOX_REGION',
  image: 'BAORI_AWS_SANDBOX_IMAGE',
  payload: 'BAORI_AWS_SANDBOX_PAYLOAD',
  signature: 'BAORI_AWS_SANDBOX_SIGNATURE',
  publicKey: 'BAORI_AWS_SANDBOX_KEY',
  cluster: 'BAORI_AWS_SANDBOX_CLUSTER_ARN',
  secret: 'BAORI_AWS_SANDBOX_SECRET_ARN',
  baseImage: 'BAORI_AWS_BASE_IMAGE',
}
