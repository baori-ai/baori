import { execFileSync, spawnSync } from 'node:child_process'
import { createHash } from 'node:crypto'
import { existsSync, mkdtempSync, readFileSync, readdirSync, rmSync, statSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { basename, dirname, join } from 'node:path'
import { fileURLToPath } from 'node:url'

import { PROGRAM } from './mac.mjs'

const MARKER = 'baori-software-key-test-build'

const ROOT = join(dirname(fileURLToPath(import.meta.url)), '../..')
/** Who may sign a Linux program, in the format of ssh-keygen: a name, then a public key. */
const SIGNERS = join(ROOT, 'helpers/presence/release-signers')
const SIGNER = 'release@baori'
/** The Apple team that may sign a Mac installer: its ten characters, and nothing else in the file. */
const TEAM = join(ROOT, 'helpers/presence/release-team')
const PURPOSE = 'baori-presence-helper'

const filesIn = (folder) =>
  readdirSync(folder, { recursive: true, encoding: 'utf8' })
    .map((name) => join(folder, name))
    .filter((file) => statSync(file).isFile())

/** The programs inside a file: itself, or what an installer of the Mac holds. */
function withPrograms(file, look) {
  if (!file.endsWith('.pkg')) return look([file])
  const folder = mkdtempSync(join(tmpdir(), 'presence-check-'))
  try {
    execFileSync('pkgutil', ['--expand-full', file, join(folder, 'opened')], { stdio: 'pipe' })
    return look(filesIn(join(folder, 'opened')))
  } finally {
    rmSync(folder, { recursive: true, force: true })
  }
}

/** The sha256 of the program a file gives a system: the file itself, or the helper an installer carries. */
const installedDigest = (file) =>
  withPrograms(file, (programs) => {
    const program = programs.find((one) => one === file || basename(one) === PROGRAM)
    if (program === undefined) throw new Error(`${basename(file)} holds no ${PROGRAM}.`)
    return createHash('sha256').update(readFileSync(program)).digest('hex')
  })

/** The systems a released file is for, as `baori doctor` names them. The Mac helper holds both processors. */
const systemsOf = (file) =>
  file.endsWith('.pkg')
    ? ['darwin-arm64', 'darwin-x64']
    : [basename(file).slice(`${PROGRAM}-`.length)]

/** The sha256 of the installed helper of each system the files are for. */
export function installedPrograms(files) {
  const found = {}
  for (const file of files)
    for (const system of systemsOf(file)) found[system] = installedDigest(file)
  return found
}

/** Refuses a file with the software key of a test build in it: a key in software proves no person was there. */
export function checkRelease(file) {
  const found = withPrograms(file, (programs) =>
    programs.some((program) => readFileSync(program).includes(MARKER)),
  )
  if (found) throw new Error(`${basename(file)} is a test build with a software key.`)
}

/** What pkgutil says of an installer that Apple's notary accepted, signed with a Developer ID. */
const APPLE = [
  /Status: signed by a developer certificate issued by Apple for distribution/u,
  /Notarization: trusted by the Apple notary service/u,
]

/** Whose certificate made the signature: the first of the chain, with the team in the last brackets of its name. */
const INSTALLER = /^\s*1\. Developer ID Installer: .+ \(([A-Z0-9]{10})\)$/mu

const signedByTeam = (file, team) => {
  const named = existsSync(team) ? readFileSync(team, 'utf8').trim() : ''
  if (named === '') return false
  const said = spawnSync('pkgutil', ['--check-signature', file], { encoding: 'utf8' })
  return (
    said.status === 0 &&
    APPLE.every((line) => line.test(said.stdout)) &&
    INSTALLER.exec(said.stdout)?.[1] === named
  )
}

const signedByPerson = (file, signers) => {
  const signature = `${file}.sig`
  if (!existsSync(signature) || !existsSync(signers)) return false
  const args = ['-Y', 'verify', '-f', signers, '-I', SIGNER, '-n', PURPOSE, '-s', signature]
  return spawnSync('ssh-keygen', args, { input: readFileSync(file) }).status === 0
}

/**
 * Refuses a file that Baori did not sign: a Mac installer needs Apple's notary and the named Apple team, a Linux
 * program a named release signer. While nobody is named, nothing passes.
 */
export function checkSigned(file, { signers = SIGNERS, team = TEAM } = {}) {
  const signed = file.endsWith('.pkg') ? signedByTeam(file, team) : signedByPerson(file, signers)
  if (!signed) throw new Error(`${basename(file)} has no right signature, so it is not published.`)
}
