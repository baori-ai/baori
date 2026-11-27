import { mkdir, readFile, writeFile } from 'node:fs/promises'
import { join } from 'node:path'
import { parseArgs } from 'node:util'

import { checkTrustPolicy } from '@baori/contract'
import { digestOf, dsseBundleOf, signEnvelopeWith, type Signer } from '@baori/contract/signing'
import { policyStrictKey, removePlanLimits, signerChoice, thisLaptop } from '@baori/signer'

import { processEnvironment } from '../../config.js'
import { badFlag } from '../../errors/cli.js'
import { policySendCi, policySendRefused } from '../../seams/errors.js'
import type { Io } from '../io.js'
import { runtimeOrigin } from './send-address.js'
import { ciIsSet } from './send-ci.js'
import { bundleType } from './send-policy.js'
import { answerOf } from './send-reply.js'

const usage = 'baori policy:remove-limits --to https://<your runtime address>'
const policyFile = '.baori/trust/trust-policy.json'
const bundleFile = '.baori/trust/trust-policy.sigstore.json'
const policyType = 'application/vnd.baori.trust-policy.v1+json'
const waitMs = 30_000

/** What baori policy:remove-limits was told. */
export interface RemoveLimitsFlags {
  readonly to: string
}

/** What the command reaches outside itself: the environment, the signer, the one HTTP call and the clock. */
export interface RemoveLimitsSeams {
  readonly env?: Readonly<Record<string, string | undefined>>
  readonly signer?: (root: string, project: string) => Promise<Signer>
  readonly fetch?: typeof fetch
  readonly clock?: () => Date
}

/** Reads the flags of baori policy:remove-limits: the runtime address, and nothing else. */
export function removeLimitsFlagsOf(args: readonly string[]): RemoveLimitsFlags {
  let values: { to?: string | boolean | undefined }
  try {
    values = parseArgs({
      args: [...args],
      options: { to: { type: 'string' } },
      strict: true,
      allowPositionals: false,
    }).values
  } catch (error) {
    throw badFlag((error as Error).message.replace(/\.$/u, ''), usage)
  }
  if (typeof values.to !== 'string') throw badFlag('baori policy:remove-limits needs --to', usage)
  return { to: values.to }
}

const presenceSigner = async (root: string, project: string): Promise<Signer> =>
  signerChoice({ strictKey: (ref) => policyStrictKey(thisLaptop())(ref) })('strict', {
    root,
    id: project,
  })

async function currentPolicy(
  root: string,
): Promise<{ bytes: Buffer; policy: ReturnType<typeof parsed> }> {
  let bytes: Buffer
  try {
    bytes = await readFile(join(root, policyFile))
  } catch {
    throw badFlag(`${policyFile} cannot be read here`, usage)
  }
  return { bytes, policy: parsed(bytes) }
}

function parsed(bytes: Buffer) {
  let json: unknown
  try {
    json = JSON.parse(bytes.toString('utf8'))
  } catch {
    throw badFlag(`${policyFile} is not JSON`, usage)
  }
  const checked = checkTrustPolicy(json)
  if (!checked.ok) throw badFlag(`${policyFile} does not match the trust policy schema`, usage)
  return checked.value
}

/**
 * baori policy:remove-limits: builds the next trust policy without plan limits, signs it once with the presence key
 * and sends it to the customer's own runtime. The runtime holds it on its widening page until a person confirms.
 * Nothing is signed, sent or written when the person leaves before the signature, or when the runtime refuses.
 */
export async function removeLimitsCommand(
  flags: RemoveLimitsFlags,
  io: Io,
  seams: RemoveLimitsSeams = {},
): Promise<number> {
  if (ciIsSet(seams.env ?? processEnvironment())) throw policySendCi()
  const origin = runtimeOrigin(flags.to)
  const { bytes, policy } = await currentPolicy(io.cwd)
  let next: ReturnType<typeof removePlanLimits>
  try {
    next = removePlanLimits(policy, {
      issuedAt: seams.clock?.() ?? new Date(),
      previousBytes: bytes,
    })
  } catch (error) {
    throw badFlag((error as Error).message.replace(/\.$/u, ''), usage)
  }
  const payload = Buffer.from(JSON.stringify(next))
  const signer = await (seams.signer ?? presenceSigner)(io.cwd, policy.project)
  const bundle = await bundleOf(payload, signer)
  const digest = digestOf(payload)
  const response = await put(seams.fetch ?? fetch, `${origin}/_baori/v1/policies/${digest}`, bundle)
  io.out(await saidOf(response, next.sequence, `${origin}/_baori/v1/widening/${digest}`))
  await mkdir(join(io.cwd, '.baori/trust'), { recursive: true })
  await writeFile(join(io.cwd, policyFile), payload)
  await writeFile(join(io.cwd, bundleFile), bundle)
  return 0
}

/** The payload signed once into the bytes of a Sigstore bundle. */
async function bundleOf(payload: Buffer, signer: Signer): Promise<Buffer> {
  const envelope = await signEnvelopeWith(policyType, payload, [signer])
  return Buffer.from(dsseBundleOf(envelope, signer.keyid))
}

/** What the runtime said: a held change names its widening page, anything else is the policy answer. */
async function saidOf(response: Response, sequence: number, page: string): Promise<string> {
  if (response.status !== 202) return answerOf(response, sequence)
  return `The runtime holds trust policy sequence ${String(sequence)}, which removes the plan limits. Confirm it on ${page}. Until then the limits stay.`
}

/** The one PUT to the runtime; an address that does not answer changes nothing. */
async function put(send: typeof fetch, url: string, bundle: Buffer): Promise<Response> {
  try {
    return await send(url, {
      method: 'PUT',
      headers: { 'content-type': bundleType },
      body: new Uint8Array(bundle),
      redirect: 'error',
      signal: AbortSignal.timeout(waitMs),
    })
  } catch {
    throw policySendRefused(
      'unreachable',
      `Nothing answered at ${new URL(url).origin}. Check the address and that the runtime is up. Nothing changed.`,
    )
  }
}
