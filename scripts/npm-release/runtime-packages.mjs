// The runtime packages of a release: one per platform with the ready guard and deploy program and the list of what is
// compiled into each, and the digest list baori checks the programs with before each start. They exist only in the
// staged copy: a workspace package for another platform would stop npm install in this repository.
import { createHash } from 'node:crypto'
import {
  chmodSync,
  copyFileSync,
  existsSync,
  mkdirSync,
  readFileSync,
  writeFileSync,
} from 'node:fs'
import { join } from 'node:path'

import { listOf, refuseWithoutList, RUNTIME_FILES } from '../runtime-sbom.mjs'
import { platformId, platformsOf, PROGRAMS, runtimePackage } from './platforms.mjs'

const DIGESTS_FILE = 'runtime-digests.json'

const EXECUTABLE = 0o755

/** The two files the deploy program embeds, which baori ships its own copy of. */
const PIN_FILES = ['runtime-pin.json', 'release-key.pub']

/** Refuses a baori whose runtime pin or release key is not the one its deploy program was built with. */
export const refuseOtherPins = (root) => {
  const differs = PIN_FILES.filter((file) => {
    const [baori, deploy] = ['packages/baori', 'runtime/cmd/deploy'].map((dir) =>
      readFileSync(join(root, dir, file)),
    )
    return !baori.equals(deploy)
  })
  if (differs.length > 0) {
    throw new Error(
      `${differs.join(' and ')} in packages/baori and in runtime/cmd/deploy are not the same: run node scripts/deploy-pin.mjs fill, commit both copies and release again.`,
    )
  }
}

const readmeOf = ({ os, cpu }) =>
  `# Baori runtime for ${os}-${cpu}\n\nThe ready guard and deploy program of Baori for this platform. The baori package installs it and checks both programs before each start. Each program has its list of what is compiled into it, a CycloneDX 1.6 file such as guard.cdx.json. There is nothing to use here directly: install baori.\n`

const manifestOf = (platform, { version, baori }) => ({
  name: runtimePackage(platform),
  version,
  description: `The ready guard and deploy program of Baori for ${platformId(platform)}.`,
  license: baori.license,
  repository: { type: baori.repository.type, url: baori.repository.url },
  os: [platform.os],
  cpu: [platform.cpu],
  files: RUNTIME_FILES,
  preferUnplugged: true,
})

const sha256 = (file) => createHash('sha256').update(readFileSync(file)).digest('hex')

const refuseProgram = (platform, said) => {
  throw new Error(
    `${said} for ${platform}, so nothing proves that these are the programs its build made: run all jobs of this run again.`,
  )
}

/**
 * Refuses programs other than the ones the build jobs made. `built` is the JSON of those jobs' outputs: for each
 * platform the sha256 of the guard, of the deploy program and of the list of each. It comes from outside the artifacts
 * that carry them, so an artifact replaced on the way is found.
 */
export const refuseOtherPrograms = ({ root, binaries, built }) => {
  const outputs = JSON.parse(built || '{}')
  for (const platform of platformsOf(root).map(platformId)) {
    const given = outputs[platform] ?? ''
    if (!/^[0-9a-f]{64}(?: [0-9a-f]{64}){3}$/.test(given))
      refuseProgram(
        platform,
        `the build job gave no sha256 of both programs and their lists ("${given}")`,
      )
    const wanted = given.split(' ')
    RUNTIME_FILES.forEach((name, at) => {
      const file = join(binaries, platform, name)
      if (!existsSync(file)) refuseProgram(platform, `the ${name} is missing`)
      if (sha256(file) !== wanted[at]) refuseProgram(platform, `the ${name} has another sha256`)
    })
  }
}

/** Writes one runtime package into the staged copy and gives it with the sha256 of each program. */
const writeRuntimePackage = (platform, { binaries, into, release }) => {
  const dir = `packages/runtime-${platformId(platform)}`
  mkdirSync(join(into, dir), { recursive: true })
  const digests = PROGRAMS.map((program) => {
    const built = join(binaries, platformId(platform), program)
    refuseWithoutList(built)
    const file = join(into, dir, program)
    copyFileSync(built, file)
    copyFileSync(listOf(built), listOf(file))
    chmodSync(file, EXECUTABLE)
    return [program, sha256(file)]
  })
  const manifest = manifestOf(platform, release)
  writeFileSync(join(into, dir, 'package.json'), `${JSON.stringify(manifest, null, 2)}\n`)
  writeFileSync(join(into, dir, 'README.md'), readmeOf(platform))
  return { dir, manifest, digests: Object.fromEntries(digests) }
}

/**
 * Adds the runtime packages to a staged copy: writes one per platform from the built binaries, gives baori its digest
 * list and lists each in baori's optionalDependencies at the exact version. Gives every staged package.
 */
export const withRuntime = ({ root, into, version, binaries, packages }) => {
  refuseOtherPins(root)
  const baori = packages.find((one) => one.manifest.name === 'baori')
  const platforms = platformsOf(root)
  const release = { version, baori: baori.manifest }
  const made = platforms.map((one) => writeRuntimePackage(one, { binaries, into, release }))
  const digests = Object.fromEntries(
    platforms.map((platform, at) => [platformId(platform), made[at].digests]),
  )
  writeFileSync(
    join(into, baori.dir, DIGESTS_FILE),
    `${JSON.stringify({ version, platforms: digests }, null, 2)}\n`,
  )
  const manifest = {
    ...baori.manifest,
    files: [...baori.manifest.files, DIGESTS_FILE],
    optionalDependencies: Object.fromEntries(made.map((one) => [one.manifest.name, version])),
  }
  writeFileSync(join(into, baori.dir, 'package.json'), `${JSON.stringify(manifest, null, 2)}\n`)
  return [
    ...packages.map((one) => (one === baori ? { dir: baori.dir, manifest } : one)),
    ...made.map(({ dir, manifest: own }) => ({ dir, manifest: own })),
  ]
}
