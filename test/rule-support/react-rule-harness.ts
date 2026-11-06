import assert from 'node:assert/strict'
import { execFileSync } from 'node:child_process'
import { readdirSync } from 'node:fs'
import { join, relative } from 'node:path'
import { fileURLToPath } from 'node:url'

export const root = fileURLToPath(new URL('../..', import.meta.url))
export const base = '.paqad/scripts/rules/react/'
export const src = 'packages/view/src/'

export interface Finding {
  readonly file: string
  readonly line?: number
  readonly message: string
}

export const findingsOf = (script: string, projectRoot: string, files: string[]): Finding[] => {
  const input = JSON.stringify({ projectRoot, files })
  const output = execFileSync('node', [join(root, base, `${script}.mjs`)], {
    input,
    encoding: 'utf8',
  })
  return (JSON.parse(output) as { findings: Finding[] }).findings
}

export const filesIn = (folder: string): string[] =>
  readdirSync(folder, { withFileTypes: true, recursive: true })
    .filter((entry) => entry.isFile())
    .map((entry) => relative(folder, join(entry.parentPath, entry.name)))
    .sort()

/** Each fixture file on its own, so one case can never hide behind another. */
export const fixtureCases = (script: string, side: string): Map<string, Finding[]> => {
  const folder = join(root, base, script, '__fixtures__', side)
  return new Map(filesIn(folder).map((file) => [file, findingsOf(script, folder, [file])]))
}

export const assertJudged = (script: string, flagged: string[], clean: string[]): void => {
  const fail = fixtureCases(script, 'fail')
  const pass = fixtureCases(script, 'pass')
  assert.deepEqual([...fail.keys()], [...flagged].sort())
  assert.deepEqual([...pass.keys()], [...clean].sort())
  for (const [file, found] of fail) assert.ok(found.length > 0, `${file} was not flagged`)
  for (const [file, found] of pass) assert.deepEqual(found, [], `${file} was flagged`)
}

export const inSrc = (...names: string[]): string[] => names.map((name) => `${src}${name}`)
