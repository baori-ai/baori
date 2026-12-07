// @obligation AC-51
import assert from 'node:assert/strict'
import { readdirSync, readFileSync } from 'node:fs'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'

const read = (file: string): string =>
  readFileSync(fileURLToPath(new URL(`../${file}`, import.meta.url)), 'utf8')

void test('AC-51: the example references of tsconfig.json follow the order of the package.json workspaces', () => {
  const examples = (paths: readonly string[]): string[] =>
    paths.filter((path) => path.startsWith('examples/'))
  const workspaces = (JSON.parse(read('package.json')) as { workspaces: string[] }).workspaces
  const references = (JSON.parse(read('tsconfig.json')) as { references: { path: string }[] })
    .references
  assert.deepEqual(examples(references.map((reference) => reference.path)), examples(workspaces))
})

/**
 * A test that pins the start of the progress.md Last updated line to a date. A regex literal escapes the bold marks
 * once and a RegExp string twice, so both count.
 */
const pinnedLastUpdated = /\^(?:\\{1,2}\*){2}Last updated:(?:\\{1,2}\*){2} \d/u

/** A listed file's text, or nothing when another test's scratch copy was removed after the listing. */
const readIfThere = (file: string): string => {
  try {
    return read(file)
  } catch (error) {
    if ((error as NodeJS.ErrnoException).code === 'ENOENT') return ''
    throw error
  }
}

void test('no test file pins the start of the progress.md Last updated line to a date', () => {
  const root = fileURLToPath(new URL('../', import.meta.url))
  const testDirs = [
    'test',
    ...readdirSync(`${root}packages`).map((name) => `packages/${name}/test`),
  ]
  const offenders = testDirs.flatMap((dir) => {
    let files: string[]
    try {
      files = readdirSync(`${root}${dir}`, { recursive: true, encoding: 'utf8' })
    } catch {
      return []
    }
    return files
      .filter((file) => file.endsWith('.ts') && !file.includes('node_modules'))
      .map((file) => `${dir}/${file}`)
      .filter((file) => pinnedLastUpdated.test(readIfThere(file)))
  })
  assert.deepEqual(offenders, [])
})
