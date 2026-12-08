/**
 * baori release, in this order with no network call: the local gate, the build, the projection, the C8 rules, the
 * signature through the Signer seam, the write into a temporary folder, the check of what was written, and the rename
 * to .baori/ship/<n>/. A release with the same content as the last one writes nothing and names the existing folder.
 */
import { isAbsolute, join } from 'node:path'

import type { Plan, Release } from '@baori/contract'
import { digestOf, type PublicKeyRef, type Signer } from '@baori/contract/signing'

import type { ReleaseSeams } from '../seams/release.js'
import type { SignerScope } from '../seams/signer.js'
import { releaseBytesOf, releaseOf, sameInputs } from './body.js'
import { gather, targetOf, type Built, type ReleaseTarget, type SourceBuilding } from './content.js'
import { checkGate } from './gate-receipt.js'
import { localPolicy, pinnedProject } from './identity.js'
import type { ImageBuilding } from './image-target.js'
import { projectionOf } from './projection.js'
import { releaseSignFailed, releaseTooLarge } from './release-errors.js'
import { checkRules, MAX_RELEASE_BYTES } from './rules.js'
import { checkPrevious, checkWritten, releaseFiles, signRelease } from './sign.js'
import type { Git } from './source/git.js'
import { shipStateOf, writeLastRelease, writeRelease, type ShipState } from './write.js'
import { BuildError } from '../errors/BuildError.js'

/** The steps of a release, in the order they run. */
type ReleaseStep = 'gate' | 'build' | 'projection' | 'c8' | 'sign' | 'write' | 'check'

/** What the build step gives: the compiled plans and the image ceiling the project sets, if any. */
interface BuiltPlans {
  readonly plans: readonly Plan[]
  readonly maxImageMb: number | undefined
}

/** One release run: the frozen seams, and what this command adds to them. */
export interface ReleaseRun extends ReleaseSeams {
  readonly root: string
  readonly scope: SignerScope
  readonly target: ReleaseTarget
  readonly build: (root: string) => Promise<BuiltPlans>
  readonly image: ImageBuilding
  readonly source: SourceBuilding
  readonly git: Git
  readonly random: (size: number) => Uint8Array
  readonly toolVersion: string
  readonly say: (line: string) => void
  readonly trace?: (step: ReleaseStep) => void
}

/** What a run came to: the folder of the release, its digest and number, and whether it was written now. */
export interface Released {
  readonly folder: string
  readonly digest: string
  readonly sequence: number
  readonly written: boolean
}

const shipDir = (run: ReleaseRun): string =>
  isAbsolute(run.writeDir) ? run.writeDir : join(run.root, run.writeDir)

const signerOf = async (run: ReleaseRun, project: string): Promise<Signer> => {
  try {
    return await run.signer(run.scope, { root: run.root, id: project })
  } catch (error) {
    if (error instanceof BuildError) throw error
    throw releaseSignFailed(error instanceof Error ? error.message.replace(/\.$/u, '') : 'unknown')
  }
}

/**
 * The keys a written release is checked with: the policy's entry for the signing key. A test-scope release signed by
 * this laptop's test key before the trust policy lists it is checked with that key alone, and the person is told so;
 * a strict release gets no such fallback, so its check refuses a key outside the policy.
 */
const keysOf = (
  run: ReleaseRun,
  signer: Signer,
  policy: readonly PublicKeyRef[],
): PublicKeyRef[] => {
  const own = (signer as Signer & { readonly publicKeyPem?: unknown }).publicKeyPem
  const listed = policy.filter((key) => key.keyid === signer.keyid)
  const scheme = signer.scheme === 'ml-dsa-65' ? undefined : signer.scheme
  if (listed.length > 0 || typeof own !== 'string' || run.scope !== 'test' || !scheme) return listed
  run.say(
    "This release is signed by this laptop's test key, which .baori/trust/trust-policy.json does not list, so it is checked against that key alone. Add the key to the trust policy with Egret's client before Egret runs this release.",
  )
  return [{ keyid: signer.keyid, scheme, publicKeyPem: own }]
}

const builtOf = async (run: ReleaseRun, project: Release['project']) => {
  run.trace?.('build')
  const plans = await run.build(run.root)
  const built: Built = await targetOf({ ...run, project, maxImageMb: plans.maxImageMb })
  run.trace?.('projection')
  return { built, projection: projectionOf(plans.plans) }
}

/** A release checked against the C8 rules and ready to sign. */
interface Prepared {
  readonly ship: ShipState
  readonly project: Release['project']
  readonly keys: readonly PublicKeyRef[]
  readonly built: Built
  readonly release: Release
  readonly bytes: Uint8Array
}

const prepare = async (run: ReleaseRun): Promise<Prepared> => {
  run.trace?.('gate')
  const gate = await run.gate(run.root)
  checkGate(gate)
  const project = pinnedProject(run.root, run)
  const policy = localPolicy(run.root)
  const ship = shipStateOf(shipDir(run), run.root)
  const { built, projection } = await builtOf(run, project)
  const since = ship.last?.release.source.commit
  const gathering = { ...run, project, trustPolicy: policy.digest, since, projection, gate }
  const content = await gather({ ...gathering, warn: run.image.warn }, built)
  run.trace?.('c8')
  const chain = { sequence: ship.sequence, previous: ship.previous }
  const release = releaseOf(content, { ...chain, createdAt: run.clock() })
  const bytes = releaseBytesOf(release)
  checkRules(release, bytes, run.scanner)
  return { ship, project, keys: policy.keys, built, release, bytes }
}

const reused = (run: ReleaseRun, { ship, release }: Prepared): Released | undefined => {
  const { last } = ship
  if (last === undefined || !sameInputs(last.release, release)) return undefined
  run.say(`Release ${String(last.release.sequence)} already holds these inputs: ${last.folder}`)
  return {
    folder: last.folder,
    digest: last.digest,
    sequence: last.release.sequence,
    written: false,
  }
}

/** A signed release: the keys it is checked with and the exact bytes of its Sigstore bundle. */
interface Signed {
  readonly keys: readonly PublicKeyRef[]
  readonly bundle: Uint8Array
}

const write = async (run: ReleaseRun, prepared: Prepared, { keys, bundle }: Signed) => {
  run.trace?.('write')
  const { archive } = prepared.built
  const files = {
    [releaseFiles.release]: prepared.bytes,
    [releaseFiles.bundle]: bundle,
    ...(archive === undefined ? {} : { [releaseFiles.source]: archive }),
  }
  const check = async (folder: string): Promise<void> => {
    run.trace?.('check')
    await checkWritten(folder, { keys })
  }
  return writeRelease(shipDir(run), { sequence: prepared.ship.sequence, files, check })
}

/** Runs one release and gives where it is. Refuses with a sentence that says the fix, leaving nothing behind. */
export async function runRelease(run: ReleaseRun): Promise<Released> {
  const prepared = await prepare(run)
  run.trace?.('sign')
  const signer = await signerOf(run, prepared.project.id)
  const keys = keysOf(run, signer, prepared.keys)
  const known = new Set(keys.map((key) => key.keyid))
  const { last } = prepared.ship
  if (last !== undefined)
    await checkPrevious(last.folder, prepared.ship.sequence - 1, [
      ...keys,
      ...prepared.keys.filter((key) => !known.has(key.keyid)),
    ])
  const again = reused(run, prepared)
  if (again !== undefined) return again
  const bundle = await signRelease(prepared.bytes, signer)
  if (bundle.length > MAX_RELEASE_BYTES) throw releaseTooLarge(bundle.length)
  const folder = await write(run, prepared, { keys, bundle })
  const { sequence } = prepared.ship
  const digest = digestOf(prepared.bytes)
  writeLastRelease(run.root, { sequence, digest })
  run.say(`Release ${String(sequence)} is written to ${folder}`)
  return { folder, digest, sequence, written: true }
}
