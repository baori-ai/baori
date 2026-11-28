import { existsSync } from 'node:fs'
import { join } from 'node:path'

import { modelBundled } from '../../../errors/cli.js'
import type { SignImage, VerifyImage } from './cosign.js'
import { agentDockerfile, storeChoiceFile } from './dockerfile.js'
import type { BuildImage, ImageBuilt } from './docker.js'
import { findModelArtifacts } from './model-weights.js'
import { publicKeyOf, signBuilt, verifySigned, type Signed } from './sign.js'
import { stageContext } from './image-context.js'
import { imageSizeWarning } from './size.js'

/** What building an agent image needs: where, what to call it, and the seams it runs through. */
export interface AgentImageBuild {
  readonly root: string
  readonly tag: string
  readonly runtimeImage: string
  readonly port: number
  readonly maxMb: number
  readonly build: BuildImage
  readonly signKey?: string
  readonly sign?: SignImage
  readonly verify?: VerifyImage
}

/** What a built image came to: the image, any size warning, and the signature when it was signed. */
export interface ImageResult {
  readonly built: ImageBuilt
  readonly warnings: readonly string[]
  readonly signed?: Signed
}

async function selfCheck(
  built: ImageBuilt,
  signed: Signed,
  options: AgentImageBuild,
): Promise<void> {
  if (options.signKey === undefined || options.verify === undefined) return
  const keyPath = publicKeyOf(options.signKey)
  if (!existsSync(keyPath)) return
  await verifySigned({ tag: built.tag, signed, keyPath, verify: options.verify })
}

async function signedWhenAsked(
  built: ImageBuilt,
  options: AgentImageBuild,
): Promise<Signed | undefined> {
  if (options.signKey === undefined || options.sign === undefined) return undefined
  const signed = await signBuilt(built, options.signKey, options.sign)
  await selfCheck(built, signed, options)
  return signed
}

/**
 * Builds the small, hardened agent image. It refuses a bundled model weight or model server before
 * any docker build (B30), refuses a store.json or connections.json holding more than names and endpoints, builds from a
 * staged context with no .env file in it, warns when the built image is over the ceiling, and signs it with the
 * customer's key when one is given.
 */
export async function buildAgentImage(options: AgentImageBuild): Promise<ImageResult> {
  const artifacts = findModelArtifacts(options.root)
  if (artifacts.length > 0) throw modelBundled(artifacts)
  const dockerfileText = agentDockerfile({
    runtimeImage: options.runtimeImage,
    port: options.port,
    store: existsSync(join(options.root, storeChoiceFile)),
  })
  const context = stageContext(options.root)
  let built: ImageBuilt
  try {
    built = await options.build({ contextDir: context.dir, dockerfileText, tag: options.tag })
  } finally {
    context.drop()
  }
  const warning = imageSizeWarning(built.bytes, options.maxMb)
  const signed = await signedWhenAsked(built, options)
  return {
    built,
    warnings: warning === undefined ? [] : [warning],
    ...(signed === undefined ? {} : { signed }),
  }
}
