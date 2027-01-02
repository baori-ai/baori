// Reads and writes the two places the bundled Paqad version lives: the pin file and the version constant.
import { execFileSync } from 'node:child_process'
import { mkdtempSync, readFileSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'

import { integrityOf, unpackTarball } from '../../plugins/build/unpack.mjs'
import { isStrictSemver } from './notes.mjs'

/** Negative when a is older than b, 0 when equal, positive when newer. */
export function compareSemver(a, b) {
  const x = a.split('.').map(Number)
  const y = b.split('.').map(Number)
  for (let i = 0; i < 3; i += 1) if (x[i] !== y[i]) return x[i] - y[i]
  return 0
}

export const readPin = (file) => JSON.parse(readFileSync(file, 'utf8'))

/** Whether a dispatched version should move the pin: 'apply', or 'duplicate' / 'older' for a no-op. */
export function pinDecision(pinned, version) {
  if (!isStrictSemver(version)) {
    throw new Error(
      `the dispatched version "${String(version)}" is not a strict semver such as 1.2.3: dispatch the exact Paqad release version.`,
    )
  }
  const order = compareSemver(version, pinned)
  if (order === 0) return 'duplicate'
  return order < 0 ? 'older' : 'apply'
}

export function writePin(file, { version, integrity, fingerprint }) {
  writeFileSync(file, `${JSON.stringify({ version, integrity, fingerprint }, null, 2)}\n`)
}

const NOTE_LINES = [
  [/^(- Version: `)[^`]*(`)/m, 'version'],
  [/^(- Integrity: `)[^`]*(`)/m, 'integrity'],
  [/^(- Fingerprint: `)[^`]*(`)/m, 'fingerprint'],
]

/** Rewrites the version, integrity and fingerprint lines of the pin note (paqad-pin.md) to the new pin. */
export function writePinNote(file, pin) {
  let text = readFileSync(file, 'utf8')
  for (const [line, key] of NOTE_LINES) {
    if (!line.test(text)) {
      throw new Error(
        `${file} has no "- ${key[0].toUpperCase()}${key.slice(1)}: \`...\`" line: restore it so the chain can update it.`,
      )
    }
    text = text.replace(line, `$1${pin[key]}$2`)
  }
  text = text.replace(/(npm view paqad-ai@)[0-9][^ ]* (dist\.integrity)/, `$1${pin.version} $2`)
  writeFileSync(file, text)
}

const CONSTANT = /(export const BUNDLED_PAQAD_VERSION = ')[^']*(')/

export function writeVersionConstant(file, version) {
  const text = readFileSync(file, 'utf8')
  if (!CONSTANT.test(text)) {
    throw new Error(
      `${file} has no "export const BUNDLED_PAQAD_VERSION = '...'" line: restore it so the chain can bump it.`,
    )
  }
  writeFileSync(file, text.replace(CONSTANT, `$1${version}$2`))
}

/**
 * Fetches the release through the injected fetcher and pins its integrity. Hands the path of the checked tarball on, so
 * nothing is fetched twice. Throws a sentence for each failure.
 */
export async function pinRelease({ version, fetchRelease }) {
  let release
  try {
    release = await fetchRelease(version)
  } catch (error) {
    throw new Error(
      `Paqad ${version} could not be fetched (${error instanceof Error ? error.message : String(error)}): check the version is on npm and dispatch again.`,
      { cause: error },
    )
  }
  if (typeof release?.tarball !== 'string' || typeof release.fingerprint !== 'string') {
    throw new Error(
      `the integrity of Paqad ${version} could not be pinned: the fetch gave no tarball or fingerprint, so dispatch again once the release is on npm.`,
    )
  }
  const integrity = integrityOf(release.tarball)
  if (release.registryIntegrity !== undefined && release.registryIntegrity !== integrity) {
    throw new Error(
      `the tarball of Paqad ${version} has integrity ${integrity} but the registry says ${release.registryIntegrity}: do not pin it, fetch it again.`,
    )
  }
  const pin = { version, integrity, fingerprint: release.fingerprint }
  return { pin, notes: release.notes, tarball: release.tarball }
}

/**
 * A fetched tarball as a release: unpacked by the build's own unpacker, which refuses links, ".." segments and
 * anything outside package/, then fingerprinted. Throws a sentence for a hostile tarball, before any pin moves.
 */
export async function releaseFromTarball(tarball, { notes, registryIntegrity, fingerprintOf }) {
  const packageDir = await unpackTarball(
    tarball,
    mkdtempSync(join(tmpdir(), 'baori-chain-unpack-')),
  )
  return { tarball, notes, registryIntegrity, fingerprint: await fingerprintOf(packageDir) }
}

/** The real fetcher: npm pack and the registry's integrity. Notes come from the dispatch, not the network. */
export async function fetchRelease(version, { notes, fingerprintOf }) {
  const into = mkdtempSync(join(tmpdir(), 'baori-chain-'))
  const out = execFileSync(
    'npm',
    ['pack', `paqad-ai@${version}`, '--ignore-scripts', '--pack-destination', into],
    { cwd: into, encoding: 'utf8' },
  )
  const tarball = join(into, out.trim().split('\n').at(-1))
  const registryIntegrity = execFileSync('npm', ['view', `paqad-ai@${version}`, 'dist.integrity'], {
    encoding: 'utf8',
  }).trim()
  return releaseFromTarball(tarball, { notes, registryIntegrity, fingerprintOf })
}
