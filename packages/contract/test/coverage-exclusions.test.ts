/**
 * Guards the coverage exclusions of the contract test script. Node 25 counts the lines of a type-only file as
 * uncovered, so each type-only src/**\/types.ts file is excluded from coverage; an excluded file must never hold code
 * that runs, or the exclusion would hide it. Generated data lists (a const of plain literals) are allowed: they hold
 * no branch or function to cover.
 */
import assert from 'node:assert/strict'
import { existsSync, readdirSync, readFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'

const root = fileURLToPath(new URL('..', import.meta.url))
const script =
  (
    JSON.parse(readFileSync(join(root, 'package.json'), 'utf8')) as {
      scripts: Record<string, string>
    }
  ).scripts.test ?? ''

const excluded = [...script.matchAll(/--test-coverage-exclude='([^']+)'/gu)]
  .map((match) => match[1] ?? '')
  .filter((path) => path.startsWith('src/'))

/** Comments, and string or template literals, in the order they start. */
const LITERAL =
  /\/\/[^\n]*|\/\*[\s\S]*?\*\/|'(?:\\.|[^'\\])*'|"(?:\\.|[^"\\])*"|`(?:\\.|[^`\\])*`/gu

/** The code of a file with comments removed (keeping their line breaks) and every literal blanked to an empty one. */
const codeOf = (text: string): string =>
  text.replace(LITERAL, (found) =>
    found.startsWith('/') ? found.replace(/[^\n]/gu, '') : `${found[0] ?? ''}${found[0] ?? ''}`,
  )

const TYPE_ONLY = /^(import type |export type |type |export interface |interface |[}\])>])/u
const CONST = /^(export )?const /u
const CODE = /\(|=>|\bfunction\b|\bnew\b|\bclass\b|\bawait\b/u

/** Each top-level statement (a line that starts at column 0) with the indented lines that continue it. */
function statementsOf(text: string): string[] {
  const statements: string[] = []
  for (const line of codeOf(text).split('\n')) {
    if (line.trim() === '') continue
    const last = statements.length - 1
    const continues = last >= 0 && /^[\s}\])]/u.test(line)
    if (continues) statements[last] = `${statements[last] ?? ''}\n${line}`
    else statements.push(line)
  }
  return statements
}

const typeOnly = (text: string): boolean =>
  statementsOf(text).every((statement) => TYPE_ONLY.test(statement))

/** A statement that runs nothing: a type, or a const of plain literal data with no call or function. */
const runsNothing = (statement: string): boolean =>
  TYPE_ONLY.test(statement) || (CONST.test(statement) && !CODE.test(statement))
const runsNothingIn = (text: string): boolean => statementsOf(text).every(runsNothing)

void test('coverage guard: every file excluded under src/ exists and holds no code that runs', () => {
  assert.ok(excluded.length > 0)
  for (const path of excluded) {
    assert.ok(existsSync(join(root, path)), `${path} is excluded from coverage but does not exist`)
    const running = statementsOf(readFileSync(join(root, path), 'utf8')).filter(
      (statement) => !runsNothing(statement),
    )
    assert.deepEqual(
      running.map((statement) => statement.split('\n')[0]),
      [],
      `${path} is excluded from coverage but holds code that runs; move it to a runtime module`,
    )
  }
})

void test('coverage guard: every type-only src/**/types.ts file is excluded from coverage', () => {
  const typeFiles = readdirSync(join(root, 'src'), { recursive: true })
    .map((name) => `src/${String(name).replaceAll('\\', '/')}`)
    .filter((path) => path === 'src/types.ts' || path.endsWith('/types.ts'))
  assert.ok(typeFiles.includes('src/crypto/types.ts'))
  for (const path of typeFiles.filter((file) => typeOnly(readFileSync(join(root, file), 'utf8')))) {
    assert.ok(
      excluded.includes(path),
      `${path} is type-only; add --test-coverage-exclude='${path}'`,
    )
  }
})

void test('coverage guard: the checker tells types, data and code apart', () => {
  assert.equal(typeOnly("import type { A } from './a.js'\nexport type B = A\n"), true)
  assert.equal(typeOnly('export interface C {\n  run: () => void\n}\n'), true)
  assert.equal(typeOnly("export const jobs = ['a'] as const\n"), false)
  assert.equal(runsNothingIn("export const jobs = [\n  'a (b)',\n] as const"), true)
  assert.equal(runsNothingIn('export const now = Date.now()'), false)
  assert.equal(runsNothingIn('export const f = (x: number) => x'), false)
  assert.equal(runsNothingIn("export { a } from './a.js'"), false)
  assert.equal(runsNothingIn('function f() {}'), false)
})
