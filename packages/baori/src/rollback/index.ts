/**
 * baori rollback: asks the connected server to run an earlier approved release again, with no rebuild. The target is
 * named (by default the newest approved release older than the one serving, never forward), what will be signed is said before the one
 * presence prompt, the request is signed at strict scope (the test key is refused) and sent to the recorded server
 * only. A repeat naming the same release is answered "already running" by the server, so a double press is safe.
 */
import { randomBytes } from 'node:crypto'

import { dsseBundleOf, signEnvelopeWith } from '@baori/contract/signing'

import { roadError, RoadError } from '../errors/road/road.js'
import { pinnedProject } from '../release/identity.js'
import { roadClientFor } from '../road/client.js'
import { readServerRecord } from '../road/record.js'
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

const utc = (when: Date): string => when.toISOString().replace(/\.\d{3}Z$/u, 'Z')

/**
 * The release to go back to: the one named, or the newest approved release older than the one serving. A rollback
 * never goes forward, so with no serving release, or none older than it, there is nothing to go back to.
 */
function targetOf(list: readonly ApprovedRelease[], to: string | undefined): ApprovedRelease {
  const newestFirst = [...list].sort((a, b) => b.approvedAt.localeCompare(a.approvedAt))
  if (to === undefined) {
    const serving = newestFirst.find((one) => one.serving)
    const found =
      serving === undefined
        ? undefined
        : newestFirst.find((one) => !one.serving && one.approvedAt < serving.approvedAt)
    if (found === undefined) throw roadError('road-no-earlier-release')
    return found
  }
  const found = newestFirst.find((one) => one.releaseDigest === to)
  if (found === undefined)
    throw roadError(
      'road-refused',
      'The server does not list that release among the last approved ones, so it cannot go back to it.',
    )
  return found
}

/** Goes back to an earlier approved release on the connected server. */
export async function runRollback(run: Rollback): Promise<RolledBack> {
  const server = await readServerRecord(run.root)
  if (server === undefined) throw roadError('road-no-server')
  const client = (run.road ?? roadClientFor)(server, run.fetch ?? fetch)
  const target = targetOf(await client.approvedReleases(run.environment), run.to)
  run.say(
    `This will roll ${run.environment} back to release ${target.releaseDigest}, approved on ${target.approvedAt.slice(0, 10)}. You confirm once with your key.`,
  )
  const project = pinnedProject(run.root, {
    clock: run.clock,
    random: run.random ?? ((size) => new Uint8Array(randomBytes(size))),
    say: run.say,
  })
  const signer = await run.signer('strict', { root: run.root, id: project.id })
  const now = run.clock()
  const request = {
    environment: run.environment,
    target_release_digest: target.releaseDigest,
    sequence: now.getTime(),
    issued_at: utc(now),
    policy_digest: server.policyDigest,
    contract_version: '1',
  }
  const envelope = await signEnvelopeWith(requestType, Buffer.from(JSON.stringify(request)), [
    signer,
  ])
  const answer = await client.putRollback(run.environment, dsseBundleOf(envelope, signer.keyid))
  if (answer.status >= 400) throw new RoadError('road-refused', answer.sentence, answer.code)
  run.say(
    answer.status === 200
      ? `${run.environment} already runs release ${target.releaseDigest}. Nothing changed.`
      : `${run.environment} now runs release ${target.releaseDigest}.`,
  )
  return { answer, target: target.releaseDigest }
}
