/**
 * The image target of a release (baori release --image), the fallback while the server cannot build the source: the
 * agent image is built on this laptop with the B26 layout through the build's image seam, and the release names it by
 * digest. A release to a location gate builds none: it names the signed image baori deploy recorded. The image is not signed here; the release that names its digest is what gets signed.
 */
import type { Release } from '@baori/contract'

import { buildAgentImage } from '../cli/build/image/build-image.js'
import type { BuildImage } from '../cli/build/image/docker.js'
import { defaultImagePort, defaultRuntimeImage } from '../cli/build/image/dockerfile.js'
import { resolveMaxImageMb } from '../cli/build/image/size.js'
import { targetsOfGate, type GateImage } from './send/gate-image.js'

/** The registry an image built on the laptop is named under until it is pushed. */
const laptopRegistry = 'localhost'

/** What building the image needs: the image seam, the platform it builds for and where to warn. */
export interface ImageBuilding {
  readonly build: BuildImage
  readonly platform: string
  readonly warn: (line: string) => void
  /** The signed image a location gate runs, which the release names instead of building one. */
  readonly signed?: GateImage
}

/** The project the image is built from: its folder, its release name and its image ceiling, if set. */
export interface ImageProject {
  readonly root: string
  readonly name: string
  readonly maxImageMb: number | undefined
}

/** Builds the agent image, or takes the signed one a gate runs, and names it as the one target of the release. */
export async function imageTargetsOf(
  project: ImageProject,
  building: ImageBuilding,
): Promise<NonNullable<Release['targets']>> {
  if (building.signed !== undefined) return targetsOfGate(building.signed, building.platform)
  const image = await buildAgentImage({
    root: project.root,
    tag: `${project.name}:latest`,
    runtimeImage: defaultRuntimeImage,
    port: defaultImagePort,
    maxMb: resolveMaxImageMb({ flagMb: undefined, configMb: project.maxImageMb }),
    build: building.build,
  })
  for (const warning of image.warnings) building.warn(warning)
  return [
    {
      platform: building.platform,
      image: { registry: laptopRegistry, repository: project.name, digest: image.built.digest },
    },
  ]
}
