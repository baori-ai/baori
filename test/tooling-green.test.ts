// @obligation AC-51
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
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
