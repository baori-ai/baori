// The docker build flags that hand a TLS-inspecting proxy's CA to the build stages of Baori's images, from
// BAORI_DOCKER_EXTRA_CA (an absolute path to one PEM file). Unset, there are none, so CI builds the images as they are;
// the Dockerfiles copy the file into a build stage only, never into the image that ships. A build context is a whole
// folder, so the file is copied into a folder of its own first: what lies beside it, such as a key, never reaches a build.
import { copyFileSync, existsSync, mkdtempSync, rmSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { basename, isAbsolute, join } from 'node:path'
import process from 'node:process'

/**
 * The flags that hand one PEM file to the build stages: a new folder that holds a copy of that file alone as the
 * extra-ca build context, and the file's name as the argument. The folder is removed when this program ends.
 */
export function caContext(file) {
  const folder = mkdtempSync(join(tmpdir(), 'baori-extra-ca-'))
  process.once('exit', () => {
    rmSync(folder, { recursive: true, force: true })
  })
  copyFileSync(file, join(folder, basename(file)))
  return ['--build-context', `extra-ca=${folder}`, '--build-arg', `EXTRA_CA_FILE=${basename(file)}`]
}

/** The --build-context and --build-arg flags for BAORI_DOCKER_EXTRA_CA, or none when it is unset. */
export function extraCaFlags(env = process.env) {
  const file = env.BAORI_DOCKER_EXTRA_CA
  if (file === undefined || file === '') return []
  if (!isAbsolute(file) || !existsSync(file))
    throw new Error(`BAORI_DOCKER_EXTRA_CA names ${file}, which is not an absolute path to a file`)
  return caContext(file)
}
