/**
 * The signed erase request (I21, I32): one DSSE bundle of payload type application/vnd.baori.erase-request.v1+json.
 * A case is named by its fingerprint only. A subject is named by its kind and id, which the server salts with a key
 * that never leaves it. Production is signed at strict scope, so a test key is refused there; every other
 * environment signs with the project's test key. The request reference is er: and the nonce, so a second send of
 * the same bundle finds the same receipt.
 */
import { randomBytes } from 'node:crypto'

import { checkEraseRequest } from '@baori/contract'
import { dsseBundleOf, signEnvelopeWith } from '@baori/contract/signing'
import { signerForScope } from '@baori/signer'

import { roadError } from '../errors/road/road.js'
import { pinnedProject } from '../release/identity.js'
import type { SignerChoice, SignerScope } from '../seams/signer.js'

/** The payload type of every erase request. */
const eraseRequestType = 'application/vnd.baori.erase-request.v1+json'

/** What one erase asks for: a case by its fingerprint, or a subject by its kind and id. */
export type EraseTarget =
  | { readonly scope: 'case'; readonly caseFingerprint: string }
  | { readonly scope: 'subject'; readonly kind: string; readonly id: string }

/** What signing an erase request runs through. */
export interface EraseSigning {
  readonly root: string
  readonly environment: string
  readonly policyDigest: string
  readonly signer: SignerChoice
  readonly clock: () => Date
  readonly random?: (size: number) => Uint8Array
  readonly say: (line: string) => void
}

/** A signed erase request: the bundle to send and the reference its receipt carries. */
export interface SignedErase {
  readonly bundle: Uint8Array
  readonly requestRef: string
}

const utc = (when: Date): string => when.toISOString().replace(/\.\d{3}Z$/u, 'Z')

/** The signer scope of an environment: strict for production, test for every other. */
const scopeOf = (environment: string): SignerScope =>
  environment === 'production' ? 'strict' : 'test'

/** The reference of a request, from its nonce. */
const requestRefOf = (nonce: string): string => `er:${nonce}`

/** What to check when a request does not match the contract, by its scope. */
const fixOf = {
  case: 'Check the case fingerprint in .baori/frozen.json and run baori erase again.',
  subject:
    'Check the kind is a short lowercase name and the id has no spaces, then run baori erase subject again.',
} as const

/** The request payload of a target, checked against the erase-request contract before anything is signed. */
function payloadOf(base: Record<string, string>, target: EraseTarget): Record<string, unknown> {
  const request =
    target.scope === 'subject'
      ? {
          ...base,
          schema_version: '1.1.0',
          scope: 'subject',
          subject: { kind: target.kind, id: target.id },
        }
      : { ...base, schema_version: '1.0.0', case_fingerprint: target.caseFingerprint }
  if (!checkEraseRequest(request).ok)
    throw roadError(
      'road-refused',
      `The erase request does not match the erase-request contract, so nothing was sent. ${fixOf[target.scope]}`,
    )
  return request
}

/** Signs one erase request with the key its environment needs. A test key for production is refused. */
export async function signErase(run: EraseSigning, target: EraseTarget): Promise<SignedErase> {
  const random = run.random ?? ((size: number) => new Uint8Array(randomBytes(size)))
  const project = pinnedProject(run.root, { clock: run.clock, random, say: run.say })
  const scope = scopeOf(run.environment)
  const signer = signerForScope(scope, await run.signer(scope, { root: run.root, id: project.id }))
  const nonce = Buffer.from(random(32)).toString('base64url')
  const payload = payloadOf(
    {
      doc_type: 'baori.erase-request',
      application: project.id,
      environment: run.environment,
      policy_digest: run.policyDigest,
      issued_at: utc(run.clock()),
      nonce,
    },
    target,
  )
  const bytes = Buffer.from(JSON.stringify(payload))
  const envelope = await signEnvelopeWith(eraseRequestType, bytes, [signer])
  return { bundle: dsseBundleOf(envelope, signer.keyid), requestRef: requestRefOf(nonce) }
}
