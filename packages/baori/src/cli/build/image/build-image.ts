import { modelBundled } from '../../../errors/cli.js'
import type { SignImage } from './cosign.js'
import { agentDockerfile } from './dockerfile.js'
import type { BuildImage, ImageBuilt } from './docker.js'
import { findModelArtifacts } from './model-weights.js'
import { signBuilt, type Signed } from './sign.js'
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
}

/** What a built image came to: the image, any size warning, and the signature when it was signed. */
export interface ImageResult {
  readonly built: ImageBuilt
  readonly warnings: readonly string[]
  readonly signed?: Signed
}

async function signedWhenAsked(
  built: ImageBuilt,
  options: AgentImageBuild,
): Promise<Signed | undefined> {
  if (options.signKey === undefined || options.sign === undefined) return undefined
  return signBuilt(built, options.signKey, options.sign)
}

/**
 * Builds the small, hardened agent image. It refuses a bundled model weight or model server before
 * any docker build (B30), warns when the built image is over the ceiling, and signs it with the
 * customer's key when one is given.
 */
export async function buildAgentImage(options: AgentImageBuild): Promise<ImageResult> {
  const artifacts = findModelArtifacts(options.root)
  if (artifacts.length > 0) throw modelBundled(artifacts)
  const dockerfileText = agentDockerfile({ runtimeImage: options.runtimeImage, port: options.port })
  const built = await options.build({ contextDir: options.root, dockerfileText, tag: options.tag })
  const warning = imageSizeWarning(built.bytes, options.maxMb)
  const signed = await signedWhenAsked(built, options)
  return {
    built,
    warnings: warning === undefined ? [] : [warning],
    ...(signed === undefined ? {} : { signed }),
  }
}
