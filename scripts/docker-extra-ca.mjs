// The docker build flags that hand a TLS-inspecting proxy's CA to the build stages of Baori's images, from
// BAORI_DOCKER_EXTRA_CA (an absolute path to one PEM file). Unset, there are none, so CI builds the images as they are;
// the Dockerfiles copy the file into a build stage only, never into the image that ships.
import { existsSync } from 'node:fs'
import { basename, dirname, isAbsolute } from 'node:path'
import process from 'node:process'

/** The --build-context and --build-arg flags for BAORI_DOCKER_EXTRA_CA, or none when it is unset. */
export function extraCaFlags(env = process.env) {
  const file = env.BAORI_DOCKER_EXTRA_CA
  if (file === undefined || file === '') return []
  if (!isAbsolute(file) || !existsSync(file))
    throw new Error(`BAORI_DOCKER_EXTRA_CA names ${file}, which is not an absolute path to a file`)
  return [
    '--build-context',
    `extra-ca=${dirname(file)}`,
    '--build-arg',
    `EXTRA_CA_FILE=${basename(file)}`,
  ]
}
