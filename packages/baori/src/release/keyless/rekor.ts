/**
 * The Rekor v1 call: one dsse entry with the envelope and the leaf certificate as its verifier. A 409 means an earlier
 * try already logged the same entry, so the client fetches that entry from the Location Rekor names, on the same
 * host only. The answer becomes the bundle's transparency log entry; one without its signed entry timestamp, its
 * inclusion proof or its signed checkpoint is refused, because the verifiers need all three.
 */
import { releaseSignFailed } from '../release-errors.js'
import { sigstoreCall, type SigstoreLine } from './net.js'

/** A transparency log entry in the Sigstore bundle's JSON form. */
export interface TlogEntry {
  readonly logIndex: string
  readonly logId: { readonly keyId: string }
  readonly kindVersion: { readonly kind: string; readonly version: string }
  readonly integratedTime: string
  readonly inclusionPromise: { readonly signedEntryTimestamp: string }
  readonly inclusionProof: {
    readonly logIndex: string
    readonly rootHash: string
    readonly treeSize: string
    readonly hashes: readonly string[]
    readonly checkpoint: { readonly envelope: string }
  }
  readonly canonicalizedBody: string
}

type Node = Record<string, unknown>

const nodeOf = (value: unknown): Node | undefined =>
  typeof value === 'object' && value !== null && !Array.isArray(value) ? (value as Node) : undefined

const HEX = /^[0-9a-f]+$/u
const b64OfHex = (value: unknown): string | undefined =>
  typeof value === 'string' && HEX.test(value)
    ? Buffer.from(value, 'hex').toString('base64')
    : undefined

const whole = (value: unknown): string | undefined =>
  typeof value === 'number' && Number.isSafeInteger(value) && value >= 0 ? String(value) : undefined

const missing = (what: string): never => {
  throw releaseSignFailed(`Rekor's entry has no ${what}, so it cannot be verified`)
}

const kindOf = (body: string): TlogEntry['kindVersion'] => {
  const parsed = nodeOf(JSON.parse(Buffer.from(body, 'base64').toString('utf8')) as unknown)
  if (typeof parsed?.kind !== 'string' || typeof parsed.apiVersion !== 'string')
    return missing('kind and version')
  return { kind: parsed.kind, version: parsed.apiVersion }
}

const proofOf = (verification: Node | undefined): TlogEntry['inclusionProof'] => {
  const proof = nodeOf(verification?.inclusionProof)
  if (proof === undefined) return missing('inclusion proof')
  const hashes = Array.isArray(proof.hashes) ? proof.hashes.map(b64OfHex) : [undefined]
  const logIndex = whole(proof.logIndex)
  const rootHash = b64OfHex(proof.rootHash)
  const treeSize = whole(proof.treeSize)
  const checkpoint = proof.checkpoint
  if (typeof checkpoint !== 'string' || checkpoint === '') return missing('signed checkpoint')
  if (logIndex === undefined || rootHash === undefined || treeSize === undefined)
    return missing('readable inclusion proof')
  if (hashes.some((hash) => hash === undefined)) return missing('readable inclusion proof')
  return {
    logIndex,
    rootHash,
    treeSize,
    hashes: hashes as string[],
    checkpoint: { envelope: checkpoint },
  }
}

const single = (answer: unknown): Node => {
  const entries = Object.values(nodeOf(answer) ?? {})
  const entry = entries.length === 1 ? nodeOf(entries[0]) : undefined
  return entry ?? missing('single entry')
}

const headOf = (entry: Node): Pick<TlogEntry, 'logIndex' | 'logId' | 'integratedTime'> => {
  const keyId = b64OfHex(entry.logID)
  const logIndex = whole(entry.logIndex)
  const integratedTime = whole(entry.integratedTime)
  if (keyId === undefined || logIndex === undefined || integratedTime === undefined)
    return missing('readable log id, index and time')
  return { logIndex, logId: { keyId }, integratedTime }
}

/** Turns Rekor's answer, one entry keyed by its uuid, into the bundle's log entry. */
export function entryOf(answer: unknown): TlogEntry {
  const entry = single(answer)
  const verification = nodeOf(entry.verification)
  const set = verification?.signedEntryTimestamp
  const body = entry.body
  if (typeof set !== 'string' || set === '') return missing('signed entry timestamp')
  if (typeof body !== 'string') return missing('readable body')
  return {
    ...headOf(entry),
    kindVersion: kindOf(body),
    inclusionPromise: { signedEntryTimestamp: set },
    inclusionProof: proofOf(verification),
    canonicalizedBody: body,
  }
}

const json = { 'content-type': 'application/json', accept: 'application/json' }

const existing = async (line: SigstoreLine, response: Response): Promise<TlogEntry> => {
  const location = response.headers.get('location')
  const url = location === null ? undefined : new URL(location, `${line.base}/`)
  if (url?.origin !== new URL(line.base).origin)
    throw releaseSignFailed(
      'Rekor says the entry exists but names no place on its own host to read it',
    )
  const again = await sigstoreCall(line, 'Rekor', {
    url: url.href,
    init: { method: 'GET', headers: json },
  })
  if (again.status !== 200)
    throw releaseSignFailed(`Rekor answered ${String(again.status)} for the existing entry`)
  return entryOf(await again.json())
}

/** Logs the envelope in Rekor and gives the entry; a 409 fetches the entry an earlier try logged. */
export async function rekorEntry(
  line: SigstoreLine,
  envelope: string,
  certificatePem: string,
): Promise<TlogEntry> {
  const proposed = {
    apiVersion: '0.0.1',
    kind: 'dsse',
    spec: {
      proposedContent: {
        envelope,
        verifiers: [Buffer.from(certificatePem).toString('base64')],
      },
    },
  }
  const response = await sigstoreCall(line, 'Rekor', {
    url: `${line.base}/api/v1/log/entries`,
    init: { method: 'POST', headers: json, body: JSON.stringify(proposed) },
  })
  if (response.status === 409) return existing(line, response)
  if (response.status !== 201 && response.status !== 200)
    throw releaseSignFailed(`Rekor refused the entry with ${String(response.status)}`)
  return entryOf(await response.json())
}
