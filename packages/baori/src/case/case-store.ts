/**
 * The case files of one project: readCase and saveCase behind the CaseFiles seam. A read refuses anything but one
 * safe YAML document that matches case.json. A save checks the schema, refuses a frozen case, scans the case again
 * through the scrub detectors and refuses, writing nothing, when anything is found.
 */
import { randomBytes } from 'node:crypto'
import { mkdir, readFile, rename, rm, writeFile } from 'node:fs/promises'
import { dirname, join } from 'node:path'

import { stringify } from 'yaml'

import { checkCaseFile, type CaseFile } from '@baori/contract'

import type { BuildError } from '../errors/BuildError.js'
import { refuseIfFrozen } from '../case-test/freeze.js'
import { casePathsOf, normalisedBytes, type CaseFiles } from '../seams/case.js'
import { caseNotFound, caseScanFailed, caseYamlUnsafe } from '../seams/errors.js'
import type { Scanner } from '../seams/scrub.js'
import { fingerprintLine } from './fingerprint-line.js'
import { safeCaseYaml } from './safe-yaml.js'

/** What a case store needs: the project folder and the scanner every save goes through. */
export interface CaseStoreOptions {
  readonly root: string
  readonly scanner: Scanner
}

/**
 * The text of a case as it is saved: one document, LF line endings, long lines kept whole. The proof is the last block,
 * so the fingerprint can leave it out.
 */
function caseText({ proof, ...file }: CaseFile): string {
  return stringify({ ...file, ...(proof === undefined ? {} : { proof }) }, { lineWidth: 0 })
}

/** The words of a case that a person wrote, which the scan reads: the case without its record and its stamps. */
function scannedText(file: CaseFile): string {
  const { agent, summary, input, amounts, expected, by, extensions } = file
  return stringify({ agent, summary, input, amounts, expected, by, extensions }, { lineWidth: 0 })
}

const shapeRefusal = (problems: readonly { path: string; message: string }[]): BuildError => {
  const first = problems.slice(0, 3).map((problem) => {
    const field = problem.path.split('/')[1] ?? 'the file'
    return `${field} ${problem.message}`
  })
  return caseYamlUnsafe(`does not match the case schema (${first.join('; ')})`)
}

const checkedCase = (value: unknown): CaseFile => {
  const checked = checkCaseFile(value)
  if (!checked.ok) throw shapeRefusal(checked.problems)
  return checked.value
}

async function realTextOf(root: string, id: string): Promise<string | undefined> {
  try {
    return await readFile(join(root, casePathsOf(id).real), 'utf8')
  } catch (error) {
    if ((error as NodeJS.ErrnoException).code === 'ENOENT') return undefined
    throw error
  }
}

async function writeWhole(path: string, text: string, mode: number): Promise<void> {
  await mkdir(dirname(path), { recursive: true })
  const staging = `${path}.${randomBytes(6).toString('hex')}.tmp`
  try {
    await writeFile(staging, text, { mode, flag: 'wx' })
    await rename(staging, path)
  } finally {
    await rm(staging, { force: true })
  }
}

/** Makes the CaseFiles of a project. */
export function createCaseFiles(options: CaseStoreOptions): CaseFiles {
  const { root, scanner } = options
  return {
    async read(id, copy) {
      const paths = casePathsOf(id)
      let text: string
      try {
        text = await readFile(join(root, copy === 'real' ? paths.real : paths.madeUp), 'utf8')
      } catch (error) {
        if ((error as NodeJS.ErrnoException).code === 'ENOENT') throw caseNotFound(id)
        throw error
      }
      normalisedBytes(text)
      const file = checkedCase(safeCaseYaml(text))
      if (file.id !== id) throw caseYamlUnsafe('names another case id than its file name')
      return file
    },
    async save(file, copy) {
      const checked = checkedCase(file)
      const paths = casePathsOf(checked.id)
      await refuseIfFrozen(root, checked.id)
      const found = scanner(scannedText(checked)).kinds
      if (found.length > 0) throw caseScanFailed(found)
      const body = caseText(checked)
      normalisedBytes(body)
      if (copy === 'real') return writeWhole(join(root, paths.real), body, 0o600)
      const real = await realTextOf(root, checked.id)
      const header = real === undefined ? '' : `# ${fingerprintLine(checked.id, real)}\n`
      return writeWhole(join(root, paths.madeUp), `${header}${body}`, 0o644)
    },
  }
}
