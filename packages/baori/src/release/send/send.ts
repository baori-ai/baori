/**
 * baori release over the road: with a connected server, the signed release bundle and the source archive go to the
 * recorded server, then the desired state, signed through the signer at the release's scope. The desired state is
 * signed before anything is sent, so a refused or cancelled signature leaves the server untouched. A source that
 * arrived with a desired state that did not is a half-send: nothing runs, and the same release sent again is accepted.
 * The desired state names the server it is for, by the id policy:send recorded, and the trusted root the laptop holds, the Sigstore root @baori/contract ships, and that root is
 * offered to the server first: the server takes it only when its own serial is lower. A keyless (--ci) signer also
 * sends the desired state's Sigstore bundle, which the server checks against its pinned CI identity.
 */
import { randomBytes } from 'node:crypto'
import { readFileSync } from 'node:fs'
import { join } from 'node:path'

import { readRelease, readTrustPolicy, type Release } from '@baori/contract'
import {
  digestOf,
  signEnvelopeWith,
  type PayloadType,
  trustedRootRef,
  type LoadedRoot,
} from '@baori/contract/signing'

import { roadError, RoadError } from '../../errors/road/road.js'
import type { SourceSending } from '../../road/client.js'
import { offerRoot, shippedRoot } from '../../road/trusted-root.js'
import type { RoadAnswer, ServerRecord } from '../../seams/road.js'
import type { SignerChoice, SignerScope } from '../../seams/signer.js'
import { releaseInputBroken } from '../release-errors.js'
import { releaseFiles } from '../sign.js'
import { keylessOf } from './keyless-bundle.js'

const desiredType = 'application/vnd.baori.c9.desired-state.v1+json' as PayloadType
const bundleMediaType = 'application/vnd.dev.sigstore.bundle.v0.3+json'
const lifetimeMs = 60 * 60 * 1000
const approvalFile = 'approval.sigstore.json'

/** One release to send: where it is, where it goes and what signs the desired state. */
export interface SendRun {
  readonly root: string
  readonly folder: string
  readonly digest: string
  readonly environment: string
  readonly scope: SignerScope
  readonly signer: SignerChoice
  readonly client: SourceSending
  readonly server: ServerRecord
  /** The id of the recorded server, which the desired state names. */
  readonly serverId: string
  readonly clock: () => Date
  readonly random?: (size: number) => Uint8Array
  readonly say: (line: string) => void
}

const utc = (when: Date): string => when.toISOString().replace(/\.\d{3}Z$/u, 'Z')

const policySequence = (root: string): number => {
  const path = '.baori/trust/trust-policy.json'
  const read = (() => {
    try {
      return readTrustPolicy(JSON.parse(readFileSync(join(root, path), 'utf8')))
    } catch {
      return undefined
    }
  })()
  if (read?.ok === true) return read.value.sequence
  throw releaseInputBroken(path, 'it cannot be read as a trust policy')
}

/** The desired state of one environment for a written release (C9 desired-state, closed). */
function desiredStateOf(
  run: SendRun,
  release: Release,
  signed: { readonly bundle: Uint8Array; readonly root: LoadedRoot; readonly server: string },
): Record<string, unknown> {
  const { bundle, root, server } = signed
  const now = run.clock()
  const target = release.targets?.[0]
  const random = run.random ?? ((size: number) => new Uint8Array(randomBytes(size)))
  return {
    environment: run.environment,
    server,
    release_digest: run.digest,
    sigstore_bundle_ref: { digest: digestOf(bundle), media_type: bundleMediaType },
    target_platform: release.source_build?.platform ?? target?.platform ?? 'linux/amd64',
    trust_policy: { digest: run.server.policyDigest, sequence: policySequence(run.root) },
    trusted_root_ref: trustedRootRef(root),
    ...(target === undefined ? {} : { image_digest: target.image.digest }),
    registry: target?.image.registry ?? 'source',
    image_signature: '',
    image_payload: '',
    projection_hash: digestOf(new TextEncoder().encode(JSON.stringify(release.projection))),
    config_version: release.release_id,
    policy_version: String(policySequence(run.root)),
    snapshot_version: '1',
    actions: ['replace', 'health', 'report'],
    issued_at: utc(now),
    expires_at: utc(new Date(now.getTime() + lifetimeMs)),
    nonce: Buffer.from(random(16)).toString('base64url'),
    sequence: now.getTime(),
    contract_version: '1',
  }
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
