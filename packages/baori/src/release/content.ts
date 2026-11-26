/**
 * What a release says, gathered from the project: the pinned project, the source (commit, dirty, the origin, the
 * authors as person ids, and the source archive or the laptop image), the builder, the projection, the gate receipt
 * and the trust policy digest. Nothing here reads a secret, a key, a prompt, run data or the environment.
 */
import type { Release } from '@baori/contract'

import { releaseAuthorUnmatched } from '../seams/errors.js'
import type { GateResult } from '../seams/release.js'
import { readFrozen } from '../seams/case.js'
import type { Content } from './body.js'
import { gateReceiptOf } from './gate-receipt.js'
import { imageTargetsOf, type ImageBuilding } from './image-target.js'
import { authorsOf, peopleOf } from './source/authors.js'
import type { Git } from './source/git.js'
import { sourceArchiveOf } from './source/source-archive.js'

/** How the server builds a source release: the pinned builder image and the platform it builds for. */
export interface SourceBuilding {
  readonly builderImage: string
  readonly platform: string
}

/** Which target a release carries: the source by default, or a laptop-built image. */
export type ReleaseTarget = 'source' | 'image'

/** What building the target reads through. */
export interface Targeting {
  readonly root: string
  readonly project: Release['project']
  readonly git: Git
  readonly target: ReleaseTarget
  readonly source: SourceBuilding
  readonly image: ImageBuilding
  readonly maxImageMb: number | undefined
}

/** The built target: source_build with the archive bytes, or the image targets. */
export type Built = Pick<Release, 'targets' | 'source_build'> & { readonly archive?: Uint8Array }

/** What gathering the content reads through. */
export interface Gathering {
  readonly root: string
  readonly project: Release['project']
  readonly trustPolicy: string
  readonly since: string | undefined
  readonly projection: Release['projection']
  readonly gate: GateResult
  readonly git: Git
  readonly toolVersion: string
  readonly warn: (line: string) => void
}

const sourceOf = (gathering: Gathering): Release['source'] => {
  const { git } = gathering
  const repository = git.remote()
  const authors = authorsOf(git.authors(gathering.since), peopleOf(gathering.root))
  if (authors.unmatched > 0) gathering.warn(releaseAuthorUnmatched(authors.unmatched).message)
  return {
    commit: git.commit(),
    dirty: git.dirty(),
    ...(repository === undefined ? {} : { repository }),
    authors,
  }
}

/** Builds the target of a release: the source archive, or the agent image on this laptop. */
export async function targetOf(gathering: Targeting): Promise<Built> {
  if (gathering.target === 'image') {
    const project = { root: gathering.root, name: gathering.project.name }
    const targets = await imageTargetsOf(
      { ...project, maxImageMb: gathering.maxImageMb },
      gathering.image,
    )
    return { targets }
  }
  const archive = sourceArchiveOf(gathering.root, gathering.git)
  const source_build = {
    digest: archive.digest,
    lockfile_digest: archive.lockfileDigest,
    size_bytes: archive.bytes.length,
    builder: { image_digest: gathering.source.builderImage },
    platform: gathering.source.platform,
  }
  return { source_build, archive: archive.bytes }
}

/** Gathers what the release says around its built target. */
export async function gather(gathering: Gathering, built: Built): Promise<Content> {
  const source = sourceOf(gathering)
  const frozen = await readFrozen(gathering.root)
  return {
    project: gathering.project,
    source,
    builder: { kind: 'person', tool: 'baori', tool_version: gathering.toolVersion },
    ...(built.targets === undefined ? {} : { targets: built.targets }),
    ...(built.source_build === undefined ? {} : { source_build: built.source_build }),
    projection: gathering.projection,
    gate: gateReceiptOf(gathering.root, gathering.gate, frozen),
    trust_policy: gathering.trustPolicy,
  }
}
