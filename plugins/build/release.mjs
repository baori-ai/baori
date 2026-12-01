// The checks of the bundled Paqad: the npm package against the pin, the engines it may not carry, the MCP tool
// standard over Baori's tool list and the documents under the published shapes (I30, AF-D166).
import { createHash } from 'node:crypto'
import { existsSync, mkdtempSync, readFileSync, statSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { listFiles, readJson, refuse, standard } from './common.mjs'
import { integrityOf, refuseEngines, unpackTarball } from './unpack.mjs'

export { ENGINES, engineProblems, integrityOf } from './unpack.mjs'

const FINGERPRINT_FILE = 'fingerprint.txt'

const sha = (bytes) => createHash('sha256').update(bytes).digest('hex')

/** The fingerprint of a Paqad release folder: sha256 over every file's path and sha256, fingerprint.txt left out. */
export function treeFingerprint(dir) {
  const lines = listFiles(dir)
    .filter((file) => file !== FINGERPRINT_FILE)
    .sort()
    .map((file) => `${file}\0${sha(readFileSync(join(dir, file)))}\n`)
  return `sha256:${sha(lines.join(''))}`
}

function packageOf({ tarball, paqadDir, pin, workDir }) {
  if (tarball === undefined) {
    if (paqadDir === undefined)
      refuse('Give the pinned paqad-ai tarball (or its unpacked package folder) to build from.')
    return paqadDir
  }
  if ((pin.integrity ?? '') === '')
    refuse(
      'The Paqad pin has no integrity. Fill integrity in plugins/baori/paqad-pin.json with the tarball sha512, then build again.',
    )
  const found = integrityOf(tarball)
  if (found !== pin.integrity)
    refuse(
      `The Paqad tarball's sha512 ${found} is not the pinned integrity ${pin.integrity}. Fetch paqad-ai@${pin.version} again with npm pack.`,
    )
  return unpackTarball(tarball, workDir ?? mkdtempSync(join(tmpdir(), 'baori-paqad-')))
}

function manifestOf(packageDir, pin, standIn) {
  if (!existsSync(packageDir) || !statSync(packageDir).isDirectory())
    refuse(`${packageDir} is not a folder. Give the unpacked paqad-ai package folder.`)
  if (existsSync(join(packageDir, 'stand-in.txt')) && !standIn)
    refuse(
      'This Paqad is a stand-in for tests. Build with the real paqad-ai package at the pinned version.',
    )
  const file = join(packageDir, 'package.json')
  const manifest = existsSync(file) ? readJson(file) : {}
  if (manifest.name !== 'paqad-ai')
    refuse(
      `The package is ${manifest.name ?? 'unnamed'}, not paqad-ai. Give the paqad-ai package npm publishes.`,
    )
  if (manifest.version !== pin.version)
    refuse(
      `The package is paqad-ai ${manifest.version ?? 'without a version'}, the pin is ${pin.version}. Fetch paqad-ai@${pin.version}.`,
    )
  return manifest
}

/**
 * The Paqad npm package checked against the pin: the tarball's sha512, then the unpacked package's name, version
 * and tree fingerprint, no stand-in unless a test asks for one and no optional engine. Refuses with the next step.
 */
export async function checkPackage({ tarball, paqadDir, pin, standIn = false, workDir }) {
  if ((pin.version ?? '') === '' || (pin.fingerprint ?? '') === '')
    refuse(
      'The Paqad pin is empty. Fill plugins/baori/paqad-pin.json from the paqad-ai npm package, then build again.',
    )
  const packageDir = await packageOf({ tarball, paqadDir, pin, workDir })
  const manifest = manifestOf(packageDir, pin, standIn)
  const fingerprint = treeFingerprint(packageDir)
  if (fingerprint !== pin.fingerprint)
    refuse(
      `Paqad's fingerprint ${fingerprint} is not the pin ${pin.fingerprint}. Fetch paqad-ai@${pin.version} again with npm pack.`,
    )
  refuseEngines(packageDir)
  const integrity = tarball === undefined ? pin.integrity : integrityOf(tarball)
  return { packageDir, dir: packageDir, version: manifest.version, fingerprint, integrity }
}

/**
 * The problems of a tool list under the name rules of the MCP tool standard: each name is thing_action, carries no
 * product prefix and ends in an action word. Run on Baori's own TOOL_NAMES, and on any list a test gives.
 */
export async function toolProblems(toolList) {
  const { conformanceProblems, TOOL_NAMES } = await standard()
  const names = toolList ?? TOOL_NAMES
  const snapshot = { revision: '', tools: names.map((name) => ({ name })), toolsPaged: true }
  return conformanceProblems({ ...snapshot, results: [], badCursor: {} })
    .filter(
      (one) => one.rule === 'name-shape' || one.message === 'name does not end in an action word',
    )
    .map((one) => `${one.rule} ${one.tool}: ${one.message}`)
}

/** The problems of the package's documents under the shapes; the list of files lives in paqad-shapes.json. */
export async function documentProblems({ packageDir, shapes }) {
  const { problemOf } = await standard()
  return (shapes.package_files ?? []).flatMap((one) => {
    const file = join(packageDir, one.file)
    if (!existsSync(file)) return [`${one.file}: the package has no such file`]
    const problem = problemOf(shapes.shapes[one.shape], readJson(file))
    return problem === undefined ? [] : [`${one.file}: ${problem}`]
  })
}
