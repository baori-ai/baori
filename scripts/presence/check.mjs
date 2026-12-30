import { execFileSync, spawnSync } from 'node:child_process'
import { existsSync, mkdtempSync, readFileSync, readdirSync, rmSync, statSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { basename, dirname, join } from 'node:path'
import { fileURLToPath } from 'node:url'

const MARKER = 'baori-software-key-test-build'

const ROOT = join(dirname(fileURLToPath(import.meta.url)), '../..')
/** Who may sign a Linux program, in the format of ssh-keygen: a name, then a public key. */
const SIGNERS = join(ROOT, 'helpers/presence/release-signers')
const SIGNER = 'release@baori'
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

const signedByApple = (file) => {
  const said = spawnSync('pkgutil', ['--check-signature', file], { encoding: 'utf8' })
  return said.status === 0 && APPLE.every((line) => line.test(said.stdout))
}

const signedByPerson = (file, signers) => {
  const signature = `${file}.sig`
  if (!existsSync(signature) || !existsSync(signers)) return false
  const args = ['-Y', 'verify', '-f', signers, '-I', SIGNER, '-n', PURPOSE, '-s', signature]
  return spawnSync('ssh-keygen', args, { input: readFileSync(file) }).status === 0
}

/** Refuses a file nobody signed: a Mac installer needs Apple's notary, a Linux program a release signer. */
export function checkSigned(file, signers = SIGNERS) {
  const signed = file.endsWith('.pkg') ? signedByApple(file) : signedByPerson(file, signers)
  if (!signed) throw new Error(`${basename(file)} has no right signature, so it is not published.`)
}
