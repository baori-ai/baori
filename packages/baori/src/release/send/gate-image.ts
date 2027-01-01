/**
 * The signed image a release to a location gate names. A gate builds nothing and puts no unsigned image live, so the
 * release carries the image baori deploy built, pushed, signed and recorded for that environment, with the payload and
 * the signature the gate's image key checks. With no record nothing is built, signed or sent.
 */
import type { Release } from '@baori/contract'

import { readRecord } from '../../cli/deploy/release/release-history.js'
import { releaseGateNoImage } from '../release-errors.js'

/** The target whose record a gate release reads: the location gate deploys to AWS. */
const gateTarget = 'aws'

/** One recorded signed image: its whole repository name, its digest, and its payload and signature as base64. */
export interface GateImage {
  readonly repository: string
  readonly digest: string
  readonly payload: string
  readonly signature: string
}

/** Where a release goes when it is for a location gate, and the signed image it puts live there. */
export interface GateSend {
  readonly location: string
  readonly image: GateImage
}

/** The live image of the record baori deploy keeps for the environment, or the refusal that says to deploy first. */
function gateImageOf(root: string, environment: string): GateImage {
  const record = readRecord({ root, target: gateTarget, environment })
  const live = record?.releases.find((one) => one.digest === record.live)
  if (live === undefined) throw releaseGateNoImage(environment)
  const { image, digest, payload, signature } = live
  return { repository: image.slice(0, image.indexOf('@')), digest, payload, signature }
}

/** Where a release with --location goes, or nothing for a release to a plain server. */
export function gateSendOf(
  root: string,
  to: { readonly location?: string; readonly environment: string },
): GateSend | undefined {
  if (to.location === undefined) return undefined
  return { location: to.location, image: gateImageOf(root, to.environment) }
}

/** The recorded image as the one target of the release. */
export function targetsOfGate(
  { repository, digest }: GateImage,
  platform: string,
): NonNullable<Release['targets']> {
  const slash = repository.indexOf('/')
  const image = {
    registry: repository.slice(0, slash),
    repository: repository.slice(slash + 1),
    digest,
  }
  return [{ platform, image }]
}
