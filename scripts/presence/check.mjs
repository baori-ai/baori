import { execFileSync, spawnSync } from 'node:child_process'
import { existsSync, mkdtempSync, readFileSync, readdirSync, rmSync, statSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { basename, join } from 'node:path'

export const MARKER = 'baori-software-key-test-build'

const WORKFLOW = 'https://github.com/baori-ai/baori/.github/workflows/presence-helpers.yml'
const SIGNED_BY = [
  '--certificate-identity',
  `${WORKFLOW}@refs/heads/main`,
  '--certificate-oidc-issuer',
  'https://token.actions.githubusercontent.com',
]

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

const signedByWorkflow = (file) => {
  const bundle = `${file}.sigstore.json`
  if (!existsSync(bundle)) return false
  const args = ['verify-blob', '--bundle', bundle, ...SIGNED_BY, file]
  return spawnSync('cosign', args, { stdio: 'ignore' }).status === 0
}

/** Refuses a file nobody signed: a Mac installer needs Apple's notary, a Linux program the workflow of main. */
export function checkSigned(file) {
  const signed = file.endsWith('.pkg') ? signedByApple(file) : signedByWorkflow(file)
  if (!signed) throw new Error(`${basename(file)} has no right signature, so it is not published.`)
}
