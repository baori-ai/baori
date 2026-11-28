/**
 * Sends a signed erase request to the connected server and reads its receipt. It posts to the recorded origin only,
 * never follows a redirect and waits 30 seconds at most. A send that got no answer is sent once more with the same
 * bundle, so the server finds the same request reference and answers with the same receipt, erasing nothing new.
 */
import { readEraseReceipt } from '@baori/contract'

import { runtimeOrigin } from '../cli/policy/send-address.js'
import { roadError } from '../errors/road/road.js'
import { answerFrom, jsonOf } from '../road/answer.js'
import { policyDigestHeader } from '../road/client.js'
import type { ServerRecord } from '../seams/road.js'
import type { EraseSubjectReport } from '../seams/ai-first.js'

const waitMs = 30_000
const bundleType = 'application/vnd.dev.sigstore.bundle.v0.3+json'

/** What the server answered to an erase: its receipt and the case fingerprints it removed. */
export interface EraseAnswer {
  readonly scope: 'case' | 'subject'
  readonly report: EraseSubjectReport
  readonly erasedCases: readonly string[]
  readonly again: boolean
}

const digest = /^sha256:[0-9a-f]{64}$/u

const casesIn = (value: unknown): string[] =>
  Array.isArray(value)
    ? value.filter((one): one is string => typeof one === 'string' && digest.test(one))
    : []

/** The receipt of an answer, read as a consumer, or a plain refusal when it is not one. */
function answerOf(body: unknown, status: number, requestRef: string): EraseAnswer {
  const held = (typeof body === 'object' && body !== null ? body : {}) as Record<string, unknown>
  const read = readEraseReceipt(held.receipt)
  if (!read.ok || read.value.request_ref !== requestRef)
    throw roadError(
      'road-refused',
      'The server answered the erase without a receipt for this request, so it is not known what it removed. Run baori erase again; the same request is safe to send twice.',
    )
  const { request_ref, subject_fingerprint, parts, still_held, scope } = read.value
  return {
    scope,
    report: { request_ref, subject_fingerprint, parts, still_held },
    erasedCases: casesIn(held.erased_cases),
    again: status === 200,
  }
}

/** One post: where it goes, the server it is for, the bundle and the fetch it goes through. */
interface Post {
  readonly url: string
  readonly server: ServerRecord
  readonly bundle: Uint8Array
  readonly fetchWith: typeof fetch
}

async function postOnce({ url, server, bundle, fetchWith }: Post): Promise<Response> {
  const response = await fetchWith(url, {
    method: 'POST',
    headers: { 'content-type': bundleType },
    body: new Uint8Array(bundle),
    redirect: 'error',
    signal: AbortSignal.timeout(waitMs),
  })
  if (response.status >= 300 && response.status < 400) throw roadError('road-redirect')
  const held = response.headers.get(policyDigestHeader)
  if (held !== null && held !== server.policyDigest) throw roadError('road-policy-mismatch')
  return response
}

async function postTwice(post: Post): Promise<Response> {
  try {
    return await postOnce(post)
  } catch (first) {
    if (first instanceof Error && first.name === 'RoadError') throw first
    try {
      return await postOnce(post)
    } catch (error) {
      if (error instanceof Error && error.name === 'RoadError') throw error
      throw roadError(
        'road-refused',
        `Nothing answered at ${post.server.origin}, so nothing was erased there. Check that the server is up, then run baori erase again.`,
      )
    }
  }
}

/** Where an erase goes: the connected server, the environment on it and the fetch it goes through. */
export interface EraseRoad {
  readonly server: ServerRecord
  readonly environment: string
  readonly fetch: typeof fetch
}

/** Posts one signed erase request for an environment and gives the server's receipt. */
export async function sendErase(
  road: EraseRoad,
  signed: { readonly bundle: Uint8Array; readonly requestRef: string },
): Promise<EraseAnswer> {
  const { server, environment } = road
  const url = `${runtimeOrigin(server.origin)}/_baori/v1/environments/${environment}/erase`
  const response = await postTwice({ url, server, bundle: signed.bundle, fetchWith: road.fetch })
  if (response.status !== 200 && response.status !== 201) {
    const answer = await answerFrom(response)
    throw roadError('road-refused', answer.sentence, answer.code)
  }
  return answerOf(await jsonOf(response), response.status, signed.requestRef)
}
