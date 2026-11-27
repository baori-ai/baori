import { randomBytes } from 'node:crypto'

import { digestOf } from '@baori/contract/signing'

import { ciLine, ciRefusalLine } from '../../release/ci/ci-line.js'
import * as ci from '../../release/ci/release-ci.js'
import type { SourceBuilding } from '../../release/content.js'
import { runRelease, type Released, type ReleaseRun } from '../../release/run-release.js'
import { shippedRoot } from '../../road/trusted-root.js'
import { noServerLine, sendRelease } from '../../release/send/send.js'
import { roadClientFor, type SourceSending } from '../../road/client.js'
import { readServerRecord } from '../../road/record.js'
import { roadError } from '../../errors/road/road.js'
import type { RoadAnswer, RoadClientFor, ServerRecord } from '../../seams/road.js'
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
export interface ReleaseCommandSeams extends ci.CiSeams {
  readonly buildGuard: typeof buildGuard
  readonly buildImage?: BuildImage
  readonly release: ReleaseSeams
  readonly git?: (root: string) => Git
  readonly random?: (size: number) => Uint8Array
  readonly platform?: string
  readonly fetch?: typeof fetch
  readonly road?: RoadClientFor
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

/** What a release came to: the release, who signed a CI release and, with a connected server, its answer. */
export interface ReleaseOutcome {
  readonly answer?: RoadAnswer
  readonly released?: Released
  readonly signer?: ci.CiSigner
}

const releasedBy = async (
  flags: ReleaseFlags,
  io: Io,
  seams: ReleaseCommandSeams,
): Promise<{ released: Released; signer?: ci.CiSigner }> => {
  const run = runOf(flags, io, seams)
  if (flags.ci !== true) return { released: await runRelease(run) }
  return ci.runCiRelease(run, ci.ciReleasingOf(seams, shippedRoot))
}

/** The seams of a CI release: the same, with a signer choice that refuses anything that would ask the person. */
const headless = (flags: ReleaseFlags, seams: ReleaseCommandSeams): ReleaseCommandSeams => {
  if (flags.ci !== true) return seams
  ci.refuseFromCi(flags)
  return { ...seams, release: { ...seams.release, signer: ci.withoutPrompt(seams.release.signer) } }
}

/**
 * baori release: runs the local gate, builds, checks the C8 rules, signs through the chosen signer and writes the
 * signed release bundle to .baori/ship/<n>/. With a connected server it then sends the source and the signed desired
 * state to it, after checking that the server holds the trust policy this project sent; with none it posts nothing
 * and says so in one line. With --ci, production and strict are refused before anything else and nothing prompts.
 */
export async function releaseOver(
  flags: ReleaseFlags,
  io: Io,
  given: ReleaseCommandSeams,
): Promise<ReleaseOutcome> {
  const seams = headless(flags, given)
  const { server, client } = await connectedServer(io, seams)
  await client?.approvedReleases(flags.environment)
  const ran = await releasedBy(flags, io, seams)
  const { released } = ran
  if (server?.server === undefined || client === undefined) {
    io.out(noServerLine)
    return ran
  }
  const answer = await sendRelease({
    root: io.cwd,
    folder: released.folder,
    digest: released.digest,
    environment: flags.environment,
    scope: flags.sign,
    signer: seams.release.signer,
    client,
    server,
    serverId: server.server,
    clock: seams.release.clock,
    ...(seams.random === undefined ? {} : { random: seams.random }),
    say: io.out,
  })
  return { ...ran, answer }
}

/** The connected server record and a road client for it, or neither when none is connected. */
async function connectedServer(
  io: Io,
  seams: ReleaseCommandSeams,
): Promise<{ server?: ServerRecord; client?: SourceSending }> {
  const server = await readServerRecord(io.cwd)
  if (server === undefined) return {}
  if (server.server === undefined) throw roadError('road-no-server-id')
  return { server, client: (seams.road ?? roadClientFor)(server, seams.fetch ?? fetch) }
}

/**
 * baori release as a command: the same run, giving the exit code. With --ci every line but one goes to stderr, and
 * stdout holds exactly one JSON line, exit 0 when the release went through and 1 when it was refused.
 */
export async function releaseCommand(
  flags: ReleaseFlags,
  io: Io,
  seams: ReleaseCommandSeams,
): Promise<number> {
  if (flags.ci !== true) {
    await releaseOver(flags, io, seams)
    return 0
  }
  try {
    io.out(ciLine(flags, await releaseOver(flags, { ...io, out: io.err }, seams)))
    return 0
  } catch (error) {
    io.out(ciRefusalLine(error))
    return 1
  }
}
