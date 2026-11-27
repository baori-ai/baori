import { readFile } from 'node:fs/promises'
import { join } from 'node:path'

import { checkTrustPolicy } from '@baori/contract'
import { digestOf, envelopeOfBundle } from '@baori/contract/signing'

import { badFlag } from '../../errors/cli.js'
import { policySendRefused } from '../../seams/errors.js'
import { sendUsage } from './send-address.js'

const policyFile = '.baori/trust/trust-policy.json'
const bundleFile = '.baori/trust/trust-policy.sigstore.json'
const policyType = 'application/vnd.baori.trust-policy.v1+json'
const bundleType = 'application/vnd.dev.sigstore.bundle.v0.3+json'
/** The runtime takes a policy body of at most 256 KiB. */
const biggestBundle = 262144

/** The signed trust policy as it goes out. */
export interface PolicyToSend {
  readonly digest: string
  readonly sequence: number
  readonly bundle: Buffer
}

async function read(root: string, path: string): Promise<Buffer> {
  try {
    return await readFile(join(root, path))
  } catch {
    throw badFlag(`${path} cannot be read here`, sendUsage)
  }
}

const refuse = (what: string): never => {
  throw badFlag(what, sendUsage)
}

/** The exact payload bytes the bundle signs, once it is a trust policy bundle. */
function payloadOf(bundle: Buffer): Buffer {
  let envelope: ReturnType<typeof envelopeOfBundle>
  try {
    envelope = envelopeOfBundle(bundle)
  } catch {
    return refuse(`${bundleFile} is not a signed trust policy bundle. Sign the policy again`)
  }
  if (envelope.payloadType !== policyType)
    refuse(`${bundleFile} does not hold a trust policy. Sign the policy again`)
  return Buffer.from(envelope.payload, 'base64')
}

/** The sequence of a policy that matches the trust policy schema. */
function sequenceOf(policy: Buffer): number {
  let parsed: unknown
  try {
    parsed = JSON.parse(policy.toString('utf8'))
  } catch {
    return refuse(`${policyFile} is not JSON`)
  }
  const checked = checkTrustPolicy(parsed)
  if (checked.ok) return checked.value.sequence
  const first = checked.problems[0]
  return refuse(
    `${policyFile} does not match the trust policy schema at ${first?.path ?? '/'} (${first?.message ?? 'invalid'})`,
  )
}

/**
 * Reads the trust policy and its Sigstore bundle, checks the policy against the schema and that the bundle signs
 * those exact bytes, and gives the digest of the payload. Nothing is verified against keys here: the runtime does
 * that, and no key is read or printed.
 */
export async function readPolicy(root: string): Promise<PolicyToSend> {
  const policy = await read(root, policyFile)
  const bundle = await read(root, bundleFile)
  if (bundle.length > biggestBundle)
    refuse(`${bundleFile} is over 256 KiB, which no runtime accepts. Make a smaller trust policy`)
  if (bundle.includes('PRIVATE KEY'))
    refuse(`${bundleFile} holds a private key. Sign the policy again`)
  const payload = payloadOf(bundle)
  if (!payload.equals(policy))
    refuse(`${bundleFile} signs a different policy than ${policyFile}. Sign the policy again`)
  return { digest: digestOf(payload), sequence: sequenceOf(policy), bundle }
}

const waitMs = 30_000

/** One PUT of a policy: the HTTP call, the runtime origin, the digest and bundle, and words added when it is unreachable. */
export interface PolicyPut {
  readonly send: typeof fetch
  readonly origin: string
  readonly digest: string
  readonly bundle: Uint8Array
  readonly after?: string
}

/**
 * The one PUT of a signed policy bundle on /_baori/v1/policies/{digest} of the runtime. It never follows a redirect,
 * and an address that does not answer is refused as unreachable.
 */
export async function putPolicy({
  send,
  origin,
  digest,
  bundle,
  after = '',
}: PolicyPut): Promise<Response> {
  try {
    return await send(`${origin}/_baori/v1/policies/${digest}`, {
      method: 'PUT',
      headers: { 'content-type': bundleType },
      body: new Uint8Array(bundle),
      redirect: 'error',
      signal: AbortSignal.timeout(waitMs),
    })
  } catch {
    throw policySendRefused(
      'unreachable',
      `Nothing answered at ${origin}. Check the address and that the runtime is up.${after}`,
    )
  }
}
