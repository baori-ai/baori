// The identity half of the setup plan: the operator user, the deployer and sweeper roles, their policies and the
// optional GitHub OIDC provider. Every create carries the sandbox tag; anything the probe found is not created again.
import {
  DEPLOYER,
  GITHUB_HOST,
  OPERATOR,
  POLICIES,
  STS,
  SWEEPER,
  policyArn,
  repositoryArn,
  roleArn,
  tagArg,
} from './names.mjs'
import { harnessPolicy, operatorPolicy, sweeperPolicy, trustPolicy } from './policies.mjs'

/** An aws CLI call in the sandbox region. */
export const aws = (inputs, ...args) => ['aws', ...args, '--region', inputs.region]

/** Twelve hours, the longest session the deployer may hold. */
const DEPLOYER_SESSION_SECONDS = '43200'

/** Creates a managed policy, or makes the document its default version when the policy is there already. */
const policySteps = (inputs, state, { name, text }) => {
  const resource = `policy ${name}`
  const arn = policyArn(inputs.account, name)
  if (!state.exists.has(`policy:${name}`)) {
    const create = ['iam', 'create-policy', '--policy-name', name, '--policy-document', text]
    return [{ resource, argv: aws(inputs, ...create, '--tags', tagArg) }]
  }
  const version = ['iam', 'create-policy-version', '--policy-arn', arn, '--policy-document', text]
  return [
    { resource, kind: 'prune-policy-versions', arn },
    { resource, argv: aws(inputs, ...version, '--set-as-default') },
  ]
}

/**
 * IAM refuses a trust policy naming a user it made moments before, with MalformedPolicyDocument: Invalid principal,
 * until the user has propagated; create-role is tried again for about a minute, and any other refusal stops at once.
 */
const PROPAGATION_RETRY = {
  on: 'MalformedPolicyDocument.*Invalid principal|Invalid principal.*MalformedPolicyDocument',
  pauseMs: 5000,
  deadlineMs: 60_000,
  hint:
    'IAM had not yet propagated the new operator user the trust policy names. Wait a few minutes, then run setup ' +
    'again; a re-run after teardown starts clean.',
}

const roleSteps = (inputs, state, { name, session }) => {
  const trust = trustPolicy(inputs.account, inputs.githubRepo)
  const resource = `role ${name}`
  if (state.exists.has(`role:${name}`)) {
    const update = [
      'iam',
      'update-assume-role-policy',
      '--role-name',
      name,
      '--policy-document',
      trust,
    ]
    return [{ resource, argv: aws(inputs, ...update) }]
  }
  const create = ['iam', 'create-role', '--role-name', name, '--assume-role-policy-document', trust]
  const longest = session === undefined ? [] : ['--max-session-duration', session]
  return [
    {
      resource,
      argv: aws(inputs, ...create, ...longest, '--tags', tagArg),
      retry: PROPAGATION_RETRY,
    },
  ]
}

const attach = (inputs, role, name) => ({
  resource: `role ${role} policy ${name}`,
  argv: aws(
    inputs,
    'iam',
    'attach-role-policy',
    '--role-name',
    role,
    '--policy-arn',
    policyArn(inputs.account, name),
  ),
})

/** The operator: a user whose one right is assuming the two sandbox roles with MFA. No key and no password. */
export const operatorSteps = (inputs, state) => {
  const created = state.exists.has('user')
    ? []
    : [
        {
          resource: `user ${OPERATOR}`,
          argv: aws(inputs, 'iam', 'create-user', '--user-name', OPERATOR, '--tags', tagArg),
        },
      ]
  const arn = policyArn(inputs.account, POLICIES.operator)
  return [
    ...policySteps(inputs, state, {
      name: POLICIES.operator,
      text: operatorPolicy(inputs.account),
    }),
    ...created,
    {
      resource: `user ${OPERATOR} policy ${POLICIES.operator}`,
      argv: aws(inputs, 'iam', 'attach-user-policy', '--user-name', OPERATOR, '--policy-arn', arn),
    },
  ]
}

/** The GitHub OIDC provider, made only with --github-repo and only when the account has none. */
export const providerSteps = (inputs, state) => {
  if (inputs.githubRepo === undefined || state.exists.has('provider')) return []
  const create = ['iam', 'create-open-id-connect-provider', '--url', `https://${GITHUB_HOST}`]
  return [
    {
      resource: `OIDC provider ${GITHUB_HOST}`,
      argv: aws(inputs, ...create, '--client-id-list', STS, '--tags', tagArg),
    },
  ]
}

/** The deployer holds exactly the awspolicy output; go run prints it into the needed capture. */
export const deployerSteps = (inputs, state) => {
  const printer = ['go', 'run', './cmd/awspolicy', '--account', inputs.account]
  const scope = [
    '--repository',
    repositoryArn(inputs),
    '--deployer',
    roleArn(inputs.account, DEPLOYER),
  ]
  return [
    {
      resource: 'the scoped policy',
      argv: [...printer, ...scope],
      cwd: 'runtime',
      capture: 'needed',
    },
    ...roleSteps(inputs, state, { name: DEPLOYER, session: DEPLOYER_SESSION_SECONDS }),
    ...policySteps(inputs, state, { name: POLICIES.needed, text: '{{needed}}' }),
    attach(inputs, DEPLOYER, POLICIES.needed),
  ]
}

/** The harness-only policy on the deployer, once the cluster's managed secret is known. */
export const harnessSteps = (inputs, state) => [
  ...policySteps(inputs, state, {
    name: POLICIES.harness,
    text: harnessPolicy(inputs, '{{secretArn}}'),
  }),
  attach(inputs, DEPLOYER, POLICIES.harness),
]

/** The separate sweeper role, the only one allowed to delete environment data. */
export const sweeperSteps = (inputs, state) => [
  ...roleSteps(inputs, state, { name: SWEEPER }),
  ...policySteps(inputs, state, { name: POLICIES.sweeper, text: sweeperPolicy(inputs) }),
  attach(inputs, SWEEPER, POLICIES.sweeper),
]
