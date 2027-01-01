/**
 * baori release over the road: with a connected server, the signed release bundle and the source archive go to the
 * recorded server, then the desired state, signed through the signer at the release's scope. The desired state is
 * signed before anything is sent, so a refused or cancelled signature leaves the server untouched. A source that
 * arrived with a desired state that did not is a half-send: nothing runs, and the same release sent again is accepted.
 * The desired state names the server it is for, by the id policy:send recorded, and the trusted root the laptop holds, the Sigstore root @baori/contract ships, and that root is
 * offered to the server first: the server takes it only when its own serial is lower. A keyless (--ci) signer also
 * sends the desired state's Sigstore bundle, which the server checks against its pinned CI identity. A release to a
 * location gate names that location inside the signed bytes and carries the signed image baori deploy recorded; one to
 * a plain server names no location.
 */
import { readFileSync } from 'node:fs'
import { join } from 'node:path'

import { readRelease, type Release } from '@baori/contract'
import { signEnvelopeWith, type PayloadType } from '@baori/contract/signing'

import { roadError, RoadError } from '../../errors/road/road.js'
import type { SourceSending } from '../../road/client.js'
import { offerRoot, shippedRoot } from '../../road/trusted-root.js'
import type { RoadAnswer } from '../../seams/road.js'
import type { SignerChoice, SignerScope } from '../../seams/signer.js'
import { releaseInputBroken } from '../release-errors.js'
import { releaseFiles } from '../sign.js'
import { desiredStateOf, type Stating } from './desired-state.js'
import { keylessOf } from './keyless-bundle.js'

const desiredType = 'application/vnd.baori.c9.desired-state.v1+json' as PayloadType
const approvalFile = 'approval.sigstore.json'

/** One release to send: where it is, where it goes and what signs the desired state. */
export interface SendRun extends Stating {
  readonly folder: string
  readonly scope: SignerScope
  readonly signer: SignerChoice
  readonly client: SourceSending
  readonly say: (line: string) => void
}

const optional = (path: string): Uint8Array | undefined => {
  try {
    return readFileSync(path)
  } catch {
    return undefined
  }
}

const refusedBy = (answer: RoadAnswer): RoadError =>
  roadError('road-refused', answer.sentence, answer.code)

const half = (said: string): RoadError =>
  roadError(
    'road-half-sent',
    `The source reached the server but the release did not: ${said} Nothing runs. Run baori release again to finish it.`,
  )

/** The written files of a release: its C8 body, its bundle and, in production, the approval bundle. */
function filesOf(run: SendRun): {
  release: Release
  bundle: Buffer
  approval: Uint8Array | undefined
} {
  const releaseBytes = readFileSync(join(run.folder, releaseFiles.release))
  const read = readRelease(JSON.parse(releaseBytes.toString('utf8')))
  if (!read.ok) throw releaseInputBroken(releaseFiles.release, 'it is not C8')
  const approval =
    run.environment === 'production' ? optional(join(run.folder, approvalFile)) : undefined
  return {
    release: read.value,
    bundle: readFileSync(join(run.folder, releaseFiles.bundle)),
    approval,
  }
}

/** Puts the source archive of a source release on the server; a refusal here is the server's own sentence. */
async function sendSource(run: SendRun, release: Release, bundle: Uint8Array): Promise<void> {
  const source = release.source_build
  if (source === undefined) return
  const archive = readFileSync(join(run.folder, releaseFiles.source))
  const stored = await run.client.putSource(source.digest, archive, bundle)
  if (stored.status >= 400) throw refusedBy(stored)
  run.say(`The source of release ${String(release.sequence)} is on the server.`)
}

/**
 * Sends one written release and gives the server's answer to the desired state. The refusal of a half-send names the
 * failed part; a refusal before anything arrived is the server's own sentence.
 */
export async function sendRelease(run: SendRun): Promise<RoadAnswer> {
  const { release, bundle, approval } = filesOf(run)
  const signer = await run.signer(run.scope, { root: run.root, id: release.project.id })
  const root = shippedRoot()
  const state = desiredStateOf(run, release, { bundle, root, server: run.serverId })
  const payload = Buffer.from(JSON.stringify(state))
  const envelope = await signEnvelopeWith(desiredType, payload, [signer])
  const desiredBundle = await keylessOf(signer)?.bundle(desiredType, payload)
  await offerRoot(run.client, root, run.say)
  await sendSource(run, release, bundle)
  const sent = release.source_build !== undefined
  let answer: RoadAnswer
  try {
    answer = await run.client.putDesired(run.environment, {
      desired: new TextEncoder().encode(JSON.stringify(envelope)),
      releaseBundle: bundle,
      ...(run.gate === undefined ? {} : { location: run.gate.location }),
      ...(approval === undefined ? {} : { approvalBundle: approval }),
      ...(desiredBundle === undefined ? {} : { desiredBundle }),
    })
  } catch (error) {
    if (sent && error instanceof RoadError) throw half(error.message)
    throw error
  }
  if (answer.status >= 400) throw sent ? half(answer.sentence) : refusedBy(answer)
  run.say(`Release ${String(release.sequence)} is sent for ${run.environment}. ${answer.sentence}`)
  return answer
}

/** The one line printed when a project has no connected server. */
export const noServerLine =
  'No server is connected, so nothing was sent. Connect one with baori policy:send --to <server address>.'
