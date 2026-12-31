// The docker flags that hand a TLS-inspecting proxy's CA to the build stages of Baori's images and to the container of
// the clean-machine check, from BAORI_DOCKER_EXTRA_CA (an absolute path to one PEM file). Unset, there are none, so CI
// builds the images and starts that container as they are; the Dockerfiles copy the file into a build stage only, never into the image that ships. A build context is a whole
// folder, so the file is copied into a folder of its own first: what lies beside it, such as a key, never reaches a build.
import { copyFileSync, mkdtempSync, rmSync, statSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { basename, isAbsolute, join } from 'node:path'
import process from 'node:process'

const MOUNTED = '/extra-ca.pem'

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

/** The file BAORI_DOCKER_EXTRA_CA names, or undefined when it is unset. A folder is refused: it could hold a key. */
function extraCaFile(env) {
  const file = env.BAORI_DOCKER_EXTRA_CA
  if (file === undefined || file === '') return undefined
  if (!isAbsolute(file) || !statSync(file, { throwIfNoEntry: false })?.isFile())
    throw new Error(`BAORI_DOCKER_EXTRA_CA names ${file}, which is not an absolute path to a file`)
  return file
}

/** The --build-context and --build-arg flags for BAORI_DOCKER_EXTRA_CA, or none when it is unset. */
export function extraCaFlags(env = process.env) {
  const file = extraCaFile(env)
  return file === undefined ? [] : caContext(file)
}

/** The docker run flags that mount that one file, read only, and have Node and npm trust it beside their own CAs. */
export function extraCaMount(env = process.env) {
  const file = extraCaFile(env)
  if (file === undefined) return []
  const mount = `"type=bind","source=${file}","target=${MOUNTED}","readonly"`
  return ['--mount', mount, '--env', `NODE_EXTRA_CA_CERTS=${MOUNTED}`]
}
