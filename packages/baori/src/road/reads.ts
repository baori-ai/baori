/** What the road reads from an answer beyond the plain ones: the pulled mark of a release and the run log. */
import { roadError } from '../errors/road/road.js'
import type { RunLogReply } from '../seams/logs.js'
import type { ApprovedRelease } from '../seams/road.js'
import { jsonOf, refusalOf } from './answer.js'

const listOf = (body: unknown): unknown[] => {
  const held = typeof body === 'object' && body !== null ? (body as Record<string, unknown>) : {}
  const list = Array.isArray(body) ? body : (held.releases ?? held.approved)
  return Array.isArray(list) ? list : []
}

/** Adds the pulled mark (pulled_at, pull_request_digest) the server gave a release in the listing. */
export function marked(
  releases: readonly ApprovedRelease[],
  body: unknown,
): readonly ApprovedRelease[] {
  const items = listOf(body).filter(
    (item): item is Record<string, unknown> => typeof item === 'object' && item !== null,
  )
  return releases.map((one) => {
    const item = items.find((entry) => (entry.release_digest ?? entry.digest) === one.releaseDigest)
    const at = item?.pulled_at
    if (typeof at !== 'string') return one
    const request = item?.pull_request_digest
    return {
      ...one,
      pulledAt: at,
      ...(typeof request === 'string' ? { pullRequestDigest: request } : {}),
    }
  })
}

/** The run log an answer carries, or the refusal of a read that failed. */
export async function runLogOf(response: Response): Promise<RunLogReply> {
  if (response.status !== 200) throw await refusalOf(response)
  const body = await jsonOf(response)
  if (typeof body !== 'object' || body === null || !Array.isArray((body as RunLogReply).runs))
    throw roadError(
      'road-refused',
      'The server answered the run log read with something unreadable.',
    )
  return body as RunLogReply
}
