import { digestOf } from '@baori/contract/signing'

import type { SourceBuilding } from '../../release/content.js'
import {
  agentDockerfile,
  defaultImagePort,
  defaultRuntimeImage,
} from '../build/image/dockerfile.js'

/**
 * The builder a source release names: until the signed builder image is published, the digest of the B26 layout the
 * server builds with, conformance/image-layout/Dockerfile.
 */
export const sourceBuilding: SourceBuilding = {
  builderImage: digestOf(
    new TextEncoder().encode(
      agentDockerfile({ runtimeImage: defaultRuntimeImage, port: defaultImagePort }),
    ),
  ),
  platform: 'linux/amd64',
}
