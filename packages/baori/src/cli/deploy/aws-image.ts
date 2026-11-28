import { mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join, resolve } from 'node:path'

import { readEnvironment } from '../../config.js'
import { buildAgentImage } from '../build/image/build-image.js'
import { cosignSign } from '../build/image/cosign.js'
import { dockerBuildImage } from '../build/image/docker.js'
import { defaultImagePort } from '../build/image/dockerfile.js'
import { publicKeyOf } from '../build/image/sign.js'
import { signPayload } from '../build/image/simple-signing.js'
import { resolveMaxImageMb } from '../build/image/size.js'
import type { Io } from '../io.js'
import { dropOnSignal } from './aws-redact.js'
import { baseImageVariable, repositoryOfBase } from './aws-prereq.js'
import { failed, payloadWithRuntime, step, type StepAnswer, type Steps } from './aws-steps.js'
import type { DeploySeams } from './deploy-command.js'
import type { DeployFlags } from './deploy-flags.js'
import { secretsOf } from './go-result.js'

const digestAtEnd = /@(sha256:[0-9a-f]{64})$/u
const imageRef = /^(.+)@(sha256:[0-9a-f]{64})$/u

/** The Go call of one deploy: its arguments, with the first policy digest only for the last step. */
export interface AwsImageRun {
  readonly flags: DeployFlags
  readonly io: Io
  readonly seams: DeploySeams
  readonly argsOf: (firstPolicyDigest?: string) => string[]
  readonly firstPolicyDigest: string
}

/** The runtime pin Go checked with the release key, and the digest the customer's base image variable may name. */
async function pinned(steps: Steps, named: string): Promise<{ pin: string; runtime: string }> {
  const pin = (await step(steps, ['--print-pin'])).pin ?? ''
  const runtime = digestAtEnd.exec(pin)?.[1]
  const at = { step: 'print the runtime pin', code: 'pin-unreadable' }
  if (runtime === undefined) throw failed(steps, at, 'the pin is not repository@sha256:<64 hex>')
  const bound = digestAtEnd.exec(named)?.[1]
  if (bound !== undefined && bound !== runtime)
    throw failed(
      steps,
      { step: 'check the base image', code: 'base-image-not-pin' },
      `${baseImageVariable} names a digest that is not the pinned runtime`,
    )
  return { pin, runtime }
}

/** The pinned runtime and the base image variable's value. */
interface Base {
  readonly pin: string
  readonly named: string
}

/** Builds the agent image FROM the pin in the customer's repository and pushes it: the pushed repository@sha256. */
async function builtAndPushed(run: AwsImageRun, steps: Steps, base: Base) {
  const { io, seams } = run
  const stamp = (seams.clock ?? (() => new Date()))().getTime()
  const built = await buildAgentImage({
    root: io.cwd,
    tag: `${repositoryOfBase(base.named)}:agent-${String(stamp)}`,
    runtimeImage: base.pin,
    port: defaultImagePort,
    maxMb: resolveMaxImageMb({ flagMb: undefined, configMb: undefined }),
    build: seams.buildImage ?? dockerBuildImage,
  }).catch((error: unknown) => {
    throw failed(steps, { step: 'build the agent image', code: 'image-build-failed' }, error)
  })
  for (const warning of built.warnings) io.err(warning)
  const pushed = (await step(steps, ['--push', built.built.tag])).pushed ?? ''
  const at = imageRef.exec(pushed)
  if (at === null)
    throw failed(
      steps,
      { step: 'push the agent image', code: 'push-unreadable' },
      'the pushed image is not repository@sha256:<64 hex>',
    )
  io.out(`pushed ${pushed}`)
  return { pushed, repository: at[1] ?? '', digest: at[2] ?? '' }
}

/** Deploys with the signed payload and signature in temporary files, dropped afterwards and on an interrupt. */
async function deployed(run: AwsImageRun, steps: Steps, signed: SignedImage): Promise<StepAnswer> {
  const dir = mkdtempSync(join(tmpdir(), 'baori-image-sig-'))
  const drop = (): void => {
    rmSync(dir, { recursive: true, force: true })
  }
  const stop = (run.seams.interrupt ?? dropOnSignal)(drop)
  try {
    const payload = join(dir, 'payload.json')
    const signature = join(dir, 'signature')
    writeFileSync(payload, signed.payload, { mode: 0o600 })
    writeFileSync(signature, signed.signature, { mode: 0o600 })
    return await step(
      steps,
      [
        '--image',
        signed.pushed,
        '--image-payload',
        payload,
        '--image-signature',
        signature,
        '--image-key',
        signed.publicKey,
      ],
      true,
    )
  } finally {
    stop()
    drop()
  }
}

interface SignedImage {
  readonly pushed: string
  readonly payload: string
  readonly signature: string
  readonly publicKey: string
}

/**
 * baori deploy --target aws: prints the checked runtime pin, builds the agent image FROM it in the customer's
 * repository, pushes it, signs the pushed digest with the pinned runtime digest bound into the payload, then deploys
 * with --image, --image-payload, --image-signature and --image-key. No key, key path or registry token is printed.
 */
export async function deployAwsImage(run: AwsImageRun): Promise<StepAnswer> {
  const { flags, io, seams } = run
  const keyPath = resolve(io.cwd, String(flags.signKey))
  const keyText = readFileSync(keyPath, 'utf8')
  const steps: Steps = {
    seams,
    secrets: [...secretsOf(flags, seams), keyText, keyText.trim(), keyPath],
    args: (more, withPolicy) => [
      ...run.argsOf(withPolicy ? run.firstPolicyDigest : undefined),
      ...more,
    ],
  }
  const named = (seams.env ?? readEnvironment)(baseImageVariable) ?? ''
  const { pin, runtime } = await pinned(steps, named)
  const image = await builtAndPushed(run, steps, { pin, named })
  const payload = payloadWithRuntime(image.repository, image.digest, runtime)
  const signed = await signPayload(payload, keyPath, seams.signImage ?? cosignSign).catch(
    (error: unknown) => {
      throw failed(steps, { step: 'sign the agent image', code: 'image-sign-failed' }, error)
    },
  )
  return deployed(run, steps, {
    pushed: image.pushed,
    payload: signed.payload,
    signature: signed.signature,
    publicKey: publicKeyOf(keyPath),
  })
}
