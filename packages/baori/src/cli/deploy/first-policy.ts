import { createPublicKey, randomBytes } from 'node:crypto'
import { existsSync } from 'node:fs'
import { mkdir, readFile, rm, writeFile } from 'node:fs/promises'
import { join } from 'node:path'

import type { EnvironmentsDoc } from '@baori/contract'
import { digestOf, dsseBundleOf, signEnvelopeWith, type Signer } from '@baori/contract/signing'
import {
  buildPolicy,
  keyIdOf,
  type EnvironmentInput,
  type KeyInput,
  type PolicyLimits,
  type PresenceKey,
  type ProjectRef,
} from '@baori/signer'

import { readEnvironmentsFile } from '../../environments/load.js'
import { badFlag } from '../../errors/cli.js'
import { pinnedProject } from '../../release/identity.js'
import type { Io } from '../io.js'
import { readPolicy } from '../policy/send-policy.js'
import { helperSigner, type PolicySigner } from '../key/policy-signer.js'
import type { DeployFlags } from './deploy-flags.js'

const folder = '.baori/trust'
const policyFile = `${folder}/trust-policy.json`
const bundleFile = `${folder}/trust-policy.sigstore.json`
const policyType = 'application/vnd.baori.trust-policy.v1+json'
const usage =
  'baori deploy --target server|aws --to https://<your runtime address> --presence-key <public key file>'
const yearMs = 365 * 24 * 60 * 60 * 1000

/** What baori deploy reaches outside itself to make the first policy: the presence helper, the clock, randomness. */
export interface FirstPolicySeams {
  readonly presence?: (key: PresenceKey, project: ProjectRef) => Promise<PolicySigner>
  readonly clock?: () => Date
  readonly random?: (size: number) => Uint8Array
}

/** The first trust policy as deploy carries it: its digest, its signed bundle, its sequence and whether this run made it. */
export interface FirstPolicy {
  readonly digest: string
  readonly sequence: number
  readonly bundle: Buffer
  readonly made: boolean
  /** The plan limits this policy carries; absent when it has none. */
  readonly limits?: PolicyLimits
}

/** The policy names only non-production environments (production is not one), so production deploys start with test. */
const policyEnvironment = (name: string): string => (name === 'production' ? 'test' : name)

/** The presence public key file (PEM or DER SubjectPublicKeyInfo) as the policy names it. */
async function presenceKeyOf(path: string): Promise<PresenceKey> {
  let bytes: Buffer
  try {
    bytes = await readFile(path)
  } catch {
    throw badFlag('--presence-key cannot be read', usage)
  }
  try {
    const key = bytes.includes('BEGIN PUBLIC KEY')
      ? createPublicKey(bytes)
      : createPublicKey({ key: bytes, format: 'der', type: 'spki' })
    const spki = key.export({ type: 'spki', format: 'der' })
    return { keyid: keyIdOf(spki), publicKey: spki.toString('base64') }
  } catch {
    throw badFlag('--presence-key is not a public key file', usage)
  }
}

/** The policy this laptop already holds: a rerun sends it again, so no second person id is ever made. */
async function held(root: string): Promise<FirstPolicy | undefined> {
  if (!existsSync(join(root, policyFile)) || !existsSync(join(root, bundleFile))) return undefined
  const read = await readPolicy(root)
  const limits = (
    JSON.parse(await readFile(join(root, policyFile), 'utf8')) as {
      limits?: { max_environments: number; max_runs_per_day?: number }
    }
  ).limits
  return {
    digest: read.digest,
    sequence: read.sequence,
    bundle: read.bundle,
    made: false,
    ...(limits === undefined
      ? {}
      : {
          limits: {
            maxEnvironments: limits.max_environments,
            ...(limits.max_runs_per_day === undefined
              ? {}
              : { maxRunsPerDay: limits.max_runs_per_day }),
          },
        }),
  }
}

/** Keeps the policy and its signed bundle in the trust folder, readable by this user only. */
async function keepFiles(root: string, payload: Buffer, bundle: Buffer): Promise<void> {
  await mkdir(join(root, folder), { recursive: true, mode: 0o700 })
  await writeFile(join(root, policyFile), payload)
  await writeFile(join(root, bundleFile), bundle)
}

/** The payload signed once by the presence signer, as the bundle the runtime takes. */
async function signedBundle(payload: Buffer, signer: Signer): Promise<Buffer> {
  return Buffer.from(
    dsseBundleOf(await signEnvelopeWith(policyType, payload, [signer]), signer.keyid),
  )
}

const strictKey = ({ keyid, publicKey }: PresenceKey, { store }: PolicySigner): KeyInput => ({
  keyId: keyid,
  publicKey,
  scopes: ['test', 'strict'],
  store,
})

/** The environment this deploy makes, reaching nobody yet, unless the environments file says its reach and limits. */
const deployedTo = (name: string, file: EnvironmentsDoc | undefined): EnvironmentInput[] =>
  file?.environments[name]?.rules === 'test'
    ? []
    : [{ name, reach: { people: [], domains: [], systems: [] } }]

/** Builds the first policy with a random person id and the presence key, signs it once, keeps both files. */
async function made(flags: DeployFlags, io: Io, seams: FirstPolicySeams): Promise<FirstPolicy> {
  if (flags.presenceKey === undefined)
    throw badFlag('baori deploy needs --presence-key for the first trust policy', usage)
  const clock = seams.clock ?? ((): Date => new Date())
  const random = seams.random ?? ((size: number): Uint8Array => randomBytes(size))
  const key = await presenceKeyOf(flags.presenceKey)
  const project = pinnedProject(io.cwd, { clock, random, say: io.out })
  const signer = await (seams.presence ?? helperSigner)(key, { root: io.cwd, id: project.id })
  const environmentsFile = await readEnvironmentsFile(io.cwd)
  const issuedAt = clock()
  const { policy } = buildPolicy(
    {
      project: project.id,
      environments: deployedTo(policyEnvironment(flags.environment), environmentsFile),
      ...(environmentsFile === undefined ? {} : { environmentsFile }),
      keys: [strictKey(key, signer)],
      ...(flags.limits === undefined ? {} : { limits: flags.limits }),
      issuedAt,
      expiresAt: new Date(issuedAt.getTime() + yearMs),
    },
    random,
    clock,
  )
  const payload = Buffer.from(JSON.stringify(policy))
  const bundle = await signedBundle(payload, signer)
  await keepFiles(io.cwd, payload, bundle)
  return {
    digest: digestOf(payload),
    sequence: policy.sequence,
    bundle,
    made: true,
    ...(flags.limits === undefined ? {} : { limits: flags.limits }),
  }
}

/** The first policy for this run: the one already kept on this laptop, or a new one. */
export async function firstPolicyOf(
  flags: DeployFlags,
  io: Io,
  seams: FirstPolicySeams,
): Promise<FirstPolicy> {
  return (await held(io.cwd)) ?? made(flags, io, seams)
}

/** Takes back the files of a policy this run made when the server turns out to hold another one. */
export async function dropMade(root: string): Promise<void> {
  await rm(join(root, policyFile), { force: true })
  await rm(join(root, bundleFile), { force: true })
}
