import { randomBytes } from 'node:crypto'

import { digestOf } from '@baori/contract/signing'

import type { SourceBuilding } from '../../release/content.js'
import { runRelease, type ReleaseRun } from '../../release/run-release.js'
import { gitAt, type Git } from '../../release/source/git.js'
import type { ReleaseSeams } from '../../seams/release.js'
import { buildProject } from '../build/build-project.js'
import { dockerBuildImage, type BuildImage } from '../build/image/docker.js'
import {
  agentDockerfile,
  defaultImagePort,
  defaultRuntimeImage,
} from '../build/image/dockerfile.js'
import type { buildGuard } from '../guard-process.js'
import type { Io } from '../io.js'
import { baoriVersion } from '../make/connector-workflow.js'
import type { ReleaseFlags } from './release-flags.js'

/**
 * What baori release runs through: the guard build its project build needs, the image build of --image, the frozen
 * release seams (gate, signer choice, scanner, clock and the ship folder), and, for a test, git and random bytes.
 */
export interface ReleaseCommandSeams {
  readonly buildGuard: typeof buildGuard
  readonly buildImage?: BuildImage
  readonly release: ReleaseSeams
  readonly git?: (root: string) => Git
  readonly random?: (size: number) => Uint8Array
  readonly platform?: string
}

/**
 * The builder a source release names: until the signed builder image is published, the digest of the B26 layout the
 * server builds with, conformance/image-layout/Dockerfile.
 */
const sourceBuilding: SourceBuilding = {
  builderImage: digestOf(
    new TextEncoder().encode(
      agentDockerfile({ runtimeImage: defaultRuntimeImage, port: defaultImagePort }),
    ),
  ),
  platform: 'linux/amd64',
}

/** The OCI platform of an image built on this machine. */
export function laptopPlatform(arch: string): string {
  return `linux/${arch === 'arm64' ? 'arm64' : 'amd64'}`
}

const runOf = (flags: ReleaseFlags, io: Io, seams: ReleaseCommandSeams): ReleaseRun => ({
  ...seams.release,
  root: io.cwd,
  scope: flags.sign,
  target: flags.target,
  build: async (root) => {
    const built = await buildProject(root, undefined, {
      buildGuard: seams.buildGuard,
      say: io.err,
      warn: io.err,
    })
    return { plans: built.plans, maxImageMb: built.project.config.build?.maxImageMb }
  },
  image: {
    build: seams.buildImage ?? dockerBuildImage,
    platform: seams.platform ?? laptopPlatform(process.arch),
    warn: io.err,
  },
  source: sourceBuilding,
  git: (seams.git ?? gitAt)(io.cwd),
  random: seams.random ?? ((size) => new Uint8Array(randomBytes(size))),
  toolVersion: baoriVersion,
  say: io.out,
})

/**
 * baori release: runs the local gate, builds, checks the C8 rules, signs through the chosen signer and writes the
 * signed release bundle to .baori/ship/<n>/. It posts nothing: handing the bundle on is Egret's client's step.
 */
export async function releaseCommand(
  flags: ReleaseFlags,
  io: Io,
  seams: ReleaseCommandSeams,
): Promise<number> {
  await runRelease(runOf(flags, io, seams))
  return 0
}
