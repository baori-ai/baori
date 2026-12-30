/**
 * The desired state of a release: what one environment of one server should run, signed by the laptop. It is the C9
 * desired-state document, a closed shape, and says which server it is for and, for a location gate, which location.
 */
import { randomBytes } from 'node:crypto'
import { readFileSync } from 'node:fs'
import { join } from 'node:path'

import { readTrustPolicy, type Release } from '@baori/contract'
import { digestOf, trustedRootRef, type LoadedRoot } from '@baori/contract/signing'

import type { ServerRecord } from '../../seams/road.js'
import { releaseInputBroken } from '../release-errors.js'
import type { GateSend } from './gate-image.js'

const bundleMediaType = 'application/vnd.dev.sigstore.bundle.v0.3+json'
const lifetimeMs = 60 * 60 * 1000

/** What a desired state is made from: the release, where it goes, the clock and the random bytes of its nonce. */
export interface Stating {
  readonly root: string
  readonly digest: string
  readonly environment: string
  readonly server: ServerRecord
  /** The id of the recorded server, which the desired state names. */
  readonly serverId: string
  /** The location gate it goes to and its signed image; absent for a plain server. */
  readonly gate?: GateSend
  readonly clock: () => Date
  readonly random?: (size: number) => Uint8Array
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

/** The fields that name the image: a gate's signed one with its location, else the registry alone and no signature. */
function imageOf(gate: GateSend | undefined, registry = 'source'): Record<string, string> {
  if (gate === undefined) return { registry, image_signature: '', image_payload: '' }
  const { repository, signature, payload } = gate.image
  return {
    location: gate.location,
    registry: repository,
    image_signature: signature,
    image_payload: payload,
  }
}

/** The desired state of one environment for a written release (C9 desired-state, closed). */
export function desiredStateOf(
  run: Stating,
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
    ...imageOf(run.gate, target?.image.registry),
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
