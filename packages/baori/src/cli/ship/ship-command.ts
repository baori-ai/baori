import { mkdirSync, writeFileSync } from 'node:fs'
import { basename, join } from 'node:path'

import { shipNoEgret, shipNoSignKey } from '../../errors/deploy/deploy-errors.js'
import { buildProject, type Built } from '../build/build-project.js'
import { buildAgentImage } from '../build/image/build-image.js'
import { cosignSign, type SignImage } from '../build/image/cosign.js'
import { dockerBuildImage, type BuildImage } from '../build/image/docker.js'
import { defaultImagePort, defaultRuntimeImage } from '../build/image/dockerfile.js'
import { resolveMaxImageMb } from '../build/image/size.js'
import type { buildGuard } from '../guard-process.js'
import type { Io } from '../io.js'
import { payloadOf, signPayload } from './simple-signing.js'
import type { ShipFlags } from './ship-flags.js'
import { egretHandOver, type HandOver, type Release } from './hand-over.js'
import { fieldsOf, step } from './steps.js'
import { readEnvironment } from '../../config.js'

/** The seams baori ship runs external tools through. */
export interface ShipSeams {
  readonly buildGuard: typeof buildGuard
  readonly buildImage?: BuildImage
  readonly signImage?: SignImage
  readonly handOver?: HandOver
  readonly env?: ((name: string) => string | undefined) | undefined
}

const base64 = (text: string): string => Buffer.from(text, 'utf8').toString('base64')

interface Shipped {
  readonly built: Built
  readonly environment: string
  readonly repository: string
  readonly digest: string
  readonly signed: { readonly payload: string; readonly signature: string }
}

function releaseOf({ built, environment, repository, digest, signed }: Shipped): Release {
  return {
    contract_version: '1',
    environment,
    registry: repository,
    image_digest: digest,
    image_payload: base64(signed.payload),
    image_signature: signed.signature,
    idempotency_key: `${environment}:${digest}`,
    projection: {
      agents: built.agents.map(({ name, module, steps }) => ({ name, module, steps })),
    },
  }
}

/** Keeps the payload and the cosign bundle beside the project, written whole, for baori deploy. */
function keep(
  root: string,
  payload: string,
  bundle: string,
): { payload: string; signature: string } {
  const folder = join(root, '.baori', 'ship')
  mkdirSync(folder, { recursive: true })
  const files = {
    payload: join(folder, 'payload.json'),
    signature: join(folder, 'signature.bundle'),
  }
  writeFileSync(files.payload, payload)
  writeFileSync(files.signature, bundle)
  return files
}

function egretOf(flags: ShipFlags, seams: ShipSeams): { url: string; key: string } {
  const env = seams.env ?? readEnvironment
  const url = env('BAORI_EGRET_URL') ?? ''
  const key = env('BAORI_EGRET_KEY') ?? ''
  if (flags.signKey === undefined) throw shipNoSignKey()
  if (!flags.dryRun && (url === '' || key === '')) throw shipNoEgret()
  return { url, key }
}

interface Shipping {
  readonly flags: ShipFlags
  readonly io: Io
  readonly seams: ShipSeams
  readonly secrets: readonly string[]
}

async function imageOf({ flags, io, seams, secrets }: Shipping) {
  const built = await step(
    { name: 'build the plans', recover: 'Fix what the build names.', secrets },
    () =>
      buildProject(io.cwd, undefined, { buildGuard: seams.buildGuard, say: io.err, warn: io.err }),
  )
  const tag = flags.imageTag ?? `${basename(io.cwd)}:latest`
  const image = await step(
    { name: 'build the image', recover: 'Check that docker is running.', secrets },
    () =>
      buildAgentImage({
        root: io.cwd,
        tag,
        runtimeImage: defaultRuntimeImage,
        port: defaultImagePort,
        maxMb: resolveMaxImageMb({
          flagMb: undefined,
          configMb: built.project.config.build?.maxImageMb,
        }),
        build: seams.buildImage ?? dockerBuildImage,
      }),
  )
  return {
    built,
    repository: flags.repository ?? tag.replace(/:[^/:]*$/u, ''),
    digest: image.built.digest,
  }
}

const signing = 'Check that --sign-key names your cosign key and cosign is installed.'

/**
 * baori ship: builds the plans and the image, signs the image's simple-signing payload with the
 * customer's key, and hands the release to Egret. --dry-run prints every field that would be sent
 * and sends nothing. Each failure names its step and how to recover; a rerun is safe.
 */
export async function shipCommand(flags: ShipFlags, io: Io, seams: ShipSeams): Promise<number> {
  const { url, key } = egretOf(flags, seams)
  const secrets = [key]
  const { built, repository, digest } = await imageOf({ flags, io, seams, secrets })
  const signed = await step({ name: 'sign', recover: signing, secrets }, () =>
    signPayload(
      payloadOf(repository, digest),
      String(flags.signKey),
      seams.signImage ?? cosignSign,
    ),
  )
  const files = keep(io.cwd, signed.payload, signed.bundle)
  const release = releaseOf({ built, environment: flags.environment, repository, digest, signed })
  if (flags.dryRun) {
    io.out('baori ship --dry-run: nothing was sent. These fields would be sent to Egret:')
    for (const line of fieldsOf(release)) io.out(line)
    return 0
  }
  const handing = {
    name: 'hand over to Egret',
    recover: 'Check BAORI_EGRET_URL and BAORI_EGRET_KEY.',
    secrets,
  }
  await step(handing, () => (seams.handOver ?? egretHandOver)({ url, key, release }))
  io.out(`shipped ${repository}@${digest} to Egret for ${flags.environment}`)
  io.out(
    `to deploy it yourself: baori deploy --target server --image ${repository}@${digest} ` +
      `--payload ${files.payload} --signature ${files.signature} --key <your public key>`,
  )
  return 0
}
