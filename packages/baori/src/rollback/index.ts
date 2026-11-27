/**
 * baori rollback: asks the connected server to run an earlier approved release again, with no rebuild. The target is
 * named (by default the newest approved release older than the one serving, never forward), what will be signed is said before the one
 * presence prompt, the request is signed at strict scope (the test key is refused) and sent to the recorded server
 * only. A repeat naming the same release is answered "already running" by the server, so a double press is safe.
 */
import { roadError } from '../errors/road/road.js'
import { roadClientFor } from '../road/client.js'
import { readServerRecord } from '../road/record.js'
import { serverRefusal } from '../seams/server-refusals.js'
import { signStrict, throwIfRefused, windowAt } from './signed.js'
import type { ApprovedRelease, RoadAnswer, RoadClientFor } from '../seams/road.js'
import type { SignerChoice } from '../seams/signer.js'

const requestType = 'application/vnd.baori.rollback-request.v1+json'

/** What a rollback is asked for, and what it runs through. */
export interface Rollback {
  readonly root: string
  readonly environment: string
  readonly to?: string
  readonly signer: SignerChoice
  readonly clock: () => Date
  readonly fetch?: typeof fetch
  readonly road?: RoadClientFor
  readonly random?: (size: number) => Uint8Array
  readonly say: (line: string) => void
}

/** What the server answered, and the release it now runs. */
export interface RolledBack {
  readonly answer: RoadAnswer
  readonly target: string
}

/**
 * The release to go back to: the one named, or the newest approved release older than the one serving. A rollback
 * never goes forward, so with no serving release, or none older than it, there is nothing to go back to.
 */
function targetOf(
  list: readonly ApprovedRelease[],
  serving: ApprovedRelease | undefined,
  to: string | undefined,
): ApprovedRelease {
  const newestFirst = [...list].sort((a, b) => b.approvedAt.localeCompare(a.approvedAt))
  if (to === undefined) {
    const found =
      serving === undefined
        ? undefined
        : newestFirst.find(
            (one) =>
              !one.serving && one.pulledAt === undefined && one.approvedAt < serving.approvedAt,
          )
    if (found === undefined) throw roadError('road-no-earlier-release')
    return found
  }
  const found = newestFirst.find((one) => one.releaseDigest === to)
  if (found === undefined)
    throw roadError(
      'road-refused',
      'The server does not list that release among the last approved ones, so it cannot go back to it.',
    )
  if (found.pulledAt !== undefined) throw serverRefusal('rollback-target-pulled')
  return found
}

/** Goes back to an earlier approved release on the connected server. */
export async function runRollback(run: Rollback): Promise<RolledBack> {
  const server = await readServerRecord(run.root)
  if (server === undefined) throw roadError('road-no-server')
  const client = (run.road ?? roadClientFor)(server, run.fetch ?? fetch)
  const listed = await client.approvedReleases(run.environment)
  const nowServing = listed.find((one) => one.serving)
  const target = targetOf(listed, nowServing, run.to)
  if (nowServing === undefined) throw roadError('road-no-earlier-release')
  run.say(
    `This will roll ${run.environment} back to release ${target.releaseDigest}, approved on ${target.approvedAt.slice(0, 10)}. You confirm once with your key.`,
  )
  const bundle = await signStrict(run, {
    type: requestType,
    build: (now) => ({
      environment: run.environment,
      target_release_digest: target.releaseDigest,
      serving_release_digest: nowServing.releaseDigest,
      sequence: now.getTime(),
      ...windowAt(now),
      policy_digest: server.policyDigest,
      contract_version: '1',
    }),
  })
  const answer = await client.putRollback(run.environment, bundle)
  throwIfRefused(answer, 'rollback-expired')
  run.say(
    answer.status === 200
      ? `${run.environment} already runs release ${target.releaseDigest}. Nothing changed.`
      : `${run.environment} now runs release ${target.releaseDigest}.`,
  )
  return { answer, target: target.releaseDigest }
}
