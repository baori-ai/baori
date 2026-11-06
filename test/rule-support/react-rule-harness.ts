import assert from 'node:assert/strict'
import { execFileSync } from 'node:child_process'
import { mkdirSync, mkdtempSync, readdirSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { dirname, join, posix, relative } from 'node:path'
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

export type Case = readonly [file: string, text: string]

const TOKENS = ':root{--duration-fast:120ms;--ease-standard:ease-out}\n'

const countOf = (script: string, [file, text]: Case): number => {
  const dir = mkdtempSync(join(tmpdir(), 'baori-evasion-'))
  try {
    const path = posix.normalize(`${src}${file}`)
    for (const [where, body] of [
      [`${src}tokens.css`, TOKENS],
      [path, text],
    ] as const) {
      mkdirSync(dirname(join(dir, where)), { recursive: true })
      writeFileSync(join(dir, where), body)
    }
    return findingsOf(script, dir, [path]).length
  } finally {
    rmSync(dir, { recursive: true, force: true })
  }
}

/** Every flagged case gives a finding and every clean one none, or the assertion names them. */
export const judge = (script: string, flagged: readonly Case[], clean: readonly Case[]): void => {
  const missed = flagged.filter((one) => countOf(script, one) === 0)
  const wrong = clean.filter((one) => countOf(script, one) > 0)
  assert.deepEqual({ missed, wrong }, { missed: [], wrong: [] })
}
