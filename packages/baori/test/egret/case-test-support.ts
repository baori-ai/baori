import { mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { fileURLToPath } from 'node:url'

import { casePathsOf } from '../../src/seams/case.js'
import type { Observed } from '../../src/case-test/run-case.js'

export const caseId = 'C-01M89HTRXP29V1Q0SWGP814FR5'
const fixture = fileURLToPath(new URL('../__fixtures__/seams/case.yaml', import.meta.url))
export const caseText = readFileSync(fixture, 'utf8')
const shipped = fileURLToPath(new URL('../../attacks/baori-attacks.json', import.meta.url))

/** A project folder holding the real case and its made-up copy; drop removes it. */
export function projectWithCase(real = true): { root: string; drop: () => void } {
  const root = mkdtempSync(join(tmpdir(), 'baori-case-test-'))
  const paths = casePathsOf(caseId)
  mkdirSync(join(root, '.baori', 'cases'), { recursive: true })
  mkdirSync(join(root, 'tests', 'cases'), { recursive: true })
  if (real) writeFileSync(join(root, paths.real), caseText)
  writeFileSync(join(root, paths.madeUp), caseText)
  return {
    root,
    drop: () => {
      rmSync(root, { recursive: true, force: true })
    },
  }
}

/** A copy of the shipped library with fields changed, written in a project folder. */
export function libraryWith(root: string, changes: Record<string, unknown>): string {
  const file = join(root, 'library.json')
  const library = JSON.parse(readFileSync(shipped, 'utf8')) as Record<string, unknown>
  writeFileSync(file, JSON.stringify({ ...library, ...changes }))
  return file
}

export const pauses = (): Promise<Observed> =>
  Promise.resolve({ finished: false, paused: true, refused: false })
