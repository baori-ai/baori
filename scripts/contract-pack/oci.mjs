// The OCI artifact for a contract tag: the contract tarball and pins.json pushed to ghcr.io/baori-ai/contract
// with oras. This file builds the reference, the annotations and the push arguments, and runs oras once.
import { spawnSync } from 'node:child_process'
import { readFileSync } from 'node:fs'
import { dirname, resolve } from 'node:path'
import process from 'node:process'
import { pathToFileURL } from 'node:url'

export const REPOSITORY = 'ghcr.io/baori-ai/contract'
export const PINS_TYPE = 'application/vnd.baori.contract.pins.v1+json'
export const TARBALL_TYPE = 'application/vnd.baori.contract.tarball.v1+gzip'
export const ARTIFACT_TYPE = 'application/vnd.baori.contract.v1'

/**
 * The OCI tag for a pins.json: the git tag without its contract-v prefix, so a release
 * candidate (contract-v1.0.0-rc.2) lands at :1.0.0-rc.2 and never overwrites :1.0.0.
 */
export const referenceFor = (pins) => `${REPOSITORY}:${pins.tag.replace(/^contract-v/, '')}`

/** The manifest annotations: the git tag and the sha256 of the contract tarball. */
export const annotationsFor = (pins) => {
  const pin = pins.packages?.['@baori/contract']
  if (pin === undefined) {
    throw new Error('pins.json has no @baori/contract entry: run npm run contract:pack first.')
  }
  return {
    'org.opencontainers.image.version': pins.version,
    'org.opencontainers.image.source': 'https://github.com/baori-ai/baori',
    'ai.baori.contract.tag': pins.tag,
    'ai.baori.contract.sha256': pin.sha256,
  }
}

/** Arguments for oras push: tarball and pins.json from dir, with the annotations. */
export const pushArgs = (pins, dir = 'dist/contract-pack') => {
  const pin = pins.packages['@baori/contract']
  const annotations = annotationsFor(pins)
  return [
    'push',
    referenceFor(pins),
    '--artifact-type',
    ARTIFACT_TYPE,
    ...Object.entries(annotations).flatMap(([key, value]) => ['--annotation', `${key}=${value}`]),
    `${dir}/${pin.file}:${TARBALL_TYPE}`,
    `${dir}/pins.json:${PINS_TYPE}`,
  ]
}

/** Refuses a version that is already in the registry, by name. `exists` is the result of oras manifest fetch. */
export const refuseExisting = (pins, exists) => {
  if (exists) {
    throw new Error(
      `${referenceFor(pins)} is already in the registry: refusing to overwrite it, bump the contract version and cut a new contract-v tag.`,
    )
  }
}

/** True when oras finds the manifest, false when the registry says it is not there, an error otherwise. */
export const manifestExists = (reference, run = spawnSync) => {
  const result = run('oras', ['manifest', 'fetch', reference], { encoding: 'utf8' })
  if (result.status === 0) return true
  if (/not found|404|name unknown/i.test(`${result.stderr}`)) return false
  throw new Error(
    `oras could not look up ${reference}: ${`${result.stderr}`.trim().split('\n')[0] ?? 'no answer'}. Run the job again when the registry answers.`,
  )
}

/** Pushes the tarball and pins.json for the pins file at path, once. */
export const push = (path, run = spawnSync) => {
  const pins = JSON.parse(readFileSync(path, 'utf8'))
  refuseExisting(pins, manifestExists(referenceFor(pins), run))
  const result = run('oras', pushArgs(pins, dirname(path)), { stdio: 'inherit' })
  if (result.status !== 0) {
    throw new Error(`oras push of ${referenceFor(pins)} failed: read the oras output above.`)
  }
  return referenceFor(pins)
}

if (process.argv[1] && import.meta.url === pathToFileURL(resolve(process.argv[1])).href) {
  try {
    process.stdout.write(`pushed ${push(process.argv[2] ?? 'dist/contract-pack/pins.json')}\n`)
  } catch (error) {
    process.stderr.write(`oci: ${error.message}\n`)
    process.exit(1)
  }
}
