import { basename } from 'node:path'

import type { CompileWarning } from '../compile/unused.js'
import { buildProject, type Built, type BuiltAgent } from './build/build-project.js'
import { buildAgentImage } from './build/image/build-image.js'
import { cosignSign, cosignVerify, type SignImage, type VerifyImage } from './build/image/cosign.js'
import { dockerBuildImage, type BuildImage } from './build/image/docker.js'
import { defaultImagePort, defaultRuntimeImage } from './build/image/dockerfile.js'
import { resolveMaxImageMb } from './build/image/size.js'
import { buildGuard } from './guard-process.js'
import type { Io } from './io.js'
import type { BuildFlags } from './parse-flags.js'

const count = (number: number, noun: string): string =>
  `${String(number)} ${noun}${number === 1 ? '' : 's'}`

/** Each agent's line, then every warning with its file. */
export function printBuilt(
  agents: readonly BuiltAgent[],
  io: Io,
  entryWarnings: readonly CompileWarning[] = [],
): void {
  for (const { name, module, steps, warnings } of agents) {
    const where = module === null ? 'no module' : `module ${module}`
    io.out(`${name}: ${where}, ${count(steps, 'step')}, ${count(warnings.length, 'warning')}`)
  }
  for (const { file, message } of [
    ...agents.flatMap(({ warnings }) => warnings),
    ...entryWarnings,
  ]) {
    io.out(`warning: ${file}: ${message}`)
  }
}

/** The seams baori build runs external tools through: the guard build, the image build and signing. */
export interface BuildCommandSeams {
  readonly buildGuard: typeof buildGuard
  readonly buildImage?: BuildImage
  readonly signImage?: SignImage
  readonly verifyImage?: VerifyImage
}

const megabytes = (bytes: number): string => String(Math.round(bytes / (1024 * 1024)))

interface ImageStep {
  readonly flags: BuildFlags
  readonly built: Built
  readonly io: Io
  readonly seams: BuildCommandSeams
}

async function imageStep({ flags, built, io, seams }: ImageStep) {
  const tag = flags.imageTag ?? `${basename(io.cwd)}:latest`
  const maxMb = resolveMaxImageMb({
    flagMb: flags.maxImageMb,
    configMb: built.project.config.build?.maxImageMb,
  })
  const result = await buildAgentImage({
    root: io.cwd,
    tag,
    runtimeImage: defaultRuntimeImage,
    port: defaultImagePort,
    maxMb,
    build: seams.buildImage ?? dockerBuildImage,
    ...(flags.signKey !== undefined && {
      signKey: flags.signKey,
      sign: seams.signImage ?? cosignSign,
      verify: seams.verifyImage ?? cosignVerify,
    }),
  })
  return result
}

/**
 * baori build: one line per agent, or the summary as one JSON object with --json. With --image it
 * also builds the small hardened container image after the plans, refusing a bundled model (B30),
 * warning on size, and signing it with --sign-key. It is the one command that asks the server of an
 * mcp connection for its tool list, through the guard.
 */
export async function buildCommand(
  flags: BuildFlags,
  io: Io,
  seams: BuildCommandSeams = { buildGuard },
): Promise<number> {
  const { json, target } = flags
  const say = json ? io.err : io.out
  const built = await buildProject(io.cwd, flags.agent, {
    buildGuard: seams.buildGuard,
    target,
    say,
    warn: io.err,
  })
  const image = flags.image ? await imageStep({ flags, built, io, seams }) : undefined
  if (json) {
    io.out(JSON.stringify({ agents: built.agents, entryWarnings: built.entryWarnings, image }))
  } else {
    printBuilt(built.agents, io, built.entryWarnings)
    if (image !== undefined) {
      const mark = image.signed === undefined ? '' : ', signed'
      io.out(`image ${image.built.tag} (${megabytes(image.built.bytes)} MB)${mark}`)
      for (const line of image.warnings) io.out(`warning: ${line}`)
    }
  }
  return 0
}
