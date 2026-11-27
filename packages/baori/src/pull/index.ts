/**
 * baori pull: asks the connected server to pull one approved release so it never serves again. The release serving now
 * is refused here before any prompt. The request is signed at strict scope with one presence prompt (the test key is
 * refused) and sent to the recorded server only. A pull is final: there is no way to un-pull.
 */
import { roadError } from '../errors/road/road.js'
import { roadClientFor } from '../road/client.js'
import { readServerRecord } from '../road/record.js'
import { signStrict, throwIfRefused, windowAt } from '../rollback/signed.js'
import { pullRequestType, type RoadAnswer, type RoadClientFor } from '../seams/road.js'
import { serverRefusal } from '../seams/server-refusals.js'
import type { SignerChoice } from '../seams/signer.js'

/** What a pull is asked for, and what it runs through. */
export interface Pull {
  readonly root: string
  readonly environment: string
  readonly releaseDigest: string
  readonly signer: SignerChoice
  readonly clock: () => Date
  readonly fetch?: typeof fetch
  readonly road?: RoadClientFor
  readonly random?: (size: number) => Uint8Array
  readonly say: (line: string) => void
}

/** What the server answered. */
export interface Pulled {
  readonly answer: RoadAnswer
  readonly releaseDigest: string
}

/** Pulls one approved release on the connected server. */
export async function runPull(run: Pull): Promise<Pulled> {
  const server = await readServerRecord(run.root)
  if (server === undefined) throw roadError('road-no-server')
  const client = (run.road ?? roadClientFor)(server, run.fetch ?? fetch)
  const listed = await client.approvedReleases(run.environment)
  const found = listed.find((one) => one.releaseDigest === run.releaseDigest)
  if (found === undefined) throw serverRefusal('pull-unknown-release')
  if (found.serving) throw serverRefusal('pull-serving-release')
  const nowServing = listed.find((one) => one.serving)
  if (nowServing === undefined) throw roadError('road-no-earlier-release')
  if (found.pulledAt !== undefined) {
    run.say(
      `Release ${run.releaseDigest} is already pulled in ${run.environment}. Nothing changed.`,
    )
    return { answer: { status: 200, sentence: '' }, releaseDigest: run.releaseDigest }
  }
  run.say(
    `This will pull release ${run.releaseDigest} in ${run.environment}. A pulled release never serves again and cannot be un-pulled. You confirm once with your key.`,
  )
  const bundle = await signStrict(run, {
    type: pullRequestType,
    build: (now) => ({
      environment: run.environment,
      release_digest: run.releaseDigest,
      serving_release_digest: nowServing.releaseDigest,
      ...windowAt(now),
      policy_digest: server.policyDigest,
      contract_version: '1',
    }),
    cancelled: `The pull was cancelled. Release ${run.releaseDigest} is not pulled.`,
  })
  const answer = await client.putPull(run.releaseDigest, bundle)
  throwIfRefused(answer, 'pull-expired')
  run.say(`Release ${run.releaseDigest} is pulled in ${run.environment} and never serves again.`)
  return { answer, releaseDigest: run.releaseDigest }
}
