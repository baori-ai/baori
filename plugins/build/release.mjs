// The checks of a Paqad release folder: the pin, the recorded handshake and the documents (I30, AF-D166).
import { spawnSync } from 'node:child_process'
import { createHash } from 'node:crypto'
import { existsSync, readFileSync } from 'node:fs'
import { join } from 'node:path'
import process from 'node:process'
import { listFiles, readJson, refuse, standard } from './common.mjs'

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

function releaseOf(paqadDir, standIn) {
  const file = join(paqadDir, 'release.json')
  if (!existsSync(file)) refuse(`${paqadDir} is not a Paqad release: release.json is missing.`)
  const release = readJson(file)
  if (release.stand_in === true && !standIn)
    refuse(
      'This Paqad is a stand-in for tests. Build with a real Paqad release at the pinned version.',
    )
  return release
}

function versionOf(paqadDir, release) {
  const asked = spawnSync(process.execPath, [join(paqadDir, release.bin), '--version'], {
    encoding: 'utf8',
  })
  return (asked.stdout ?? '').trim()
}

/** The release folder of Paqad, checked against the pin. Refuses with the next step; gives what the build needs. */
export function checkRelease({ paqadDir, pin, standIn = false }) {
  if (pin.version === '' || pin.fingerprint === '')
    refuse(
      'The Paqad pin is empty. Fill plugins/baori/paqad-pin.json from a Paqad release, then build again.',
    )
  const release = releaseOf(paqadDir, standIn)
  const said = versionOf(paqadDir, release)
  if (said !== pin.version || release.version !== pin.version)
    refuse(
      `Paqad says version ${said || 'nothing'}, the pin is ${pin.version}. Fetch the pinned release.`,
    )
  const found = treeFingerprint(paqadDir)
  const file = join(paqadDir, FINGERPRINT_FILE)
  const declared = existsSync(file) ? readFileSync(file, 'utf8').trim() : ''
  if (found !== pin.fingerprint || declared !== pin.fingerprint)
    refuse(
      `Paqad's fingerprint ${found} is not the pin ${pin.fingerprint}. Fetch the pinned release again.`,
    )
  return release
}

/** The problems of Paqad's recorded handshake under the MCP tool standard, and of its documents under the shapes. */
export async function paqadProblems({ paqadDir, release, shapes }) {
  const { conformanceProblems, problemOf } = await standard()
  const handshake = readJson(join(paqadDir, release.handshake))
  const tools = conformanceProblems(handshake).map(
    (one) => `${one.rule}${one.tool === undefined ? '' : ` ${one.tool}`}: ${one.message}`,
  )
  const documents = release.contracts.flatMap((one) => {
    const problem = problemOf(shapes[one.shape], readJson(join(paqadDir, one.file)))
    return problem === undefined ? [] : [`${one.file}: ${problem}`]
  })
  return { tools, documents, names: handshake.tools.map((tool) => tool.name) }
}
