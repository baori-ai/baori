import assert from 'node:assert/strict'
import { existsSync, readFileSync, readdirSync } from 'node:fs'
import { dirname, join, resolve } from 'node:path'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'

const testRoot = fileURLToPath(new URL('.', import.meta.url))
const placeholder = /from '(BAORI)'/u
const rewrite = /\.replace(All)?\(\s*'BAORI'/u
const localImport = /from '(\.{1,2}\/[^']+)\.js'/gu

const testFiles = (): string[] =>
  readdirSync(testRoot, { withFileTypes: true, recursive: true })
    .filter((entry) => entry.isFile() && entry.name.endsWith('.ts'))
    .map((entry) => join(entry.parentPath, entry.name))
    .filter((path) => !path.includes('__fixtures__/tmp-'))

/** Whether the file, or a test module it imports, rewrites BAORI to the source path before writing it. */
const rewrites = (file: string, seen = new Set<string>()): boolean => {
  if (seen.has(file) || !existsSync(file)) return false
  seen.add(file)
  const text = readFileSync(file, 'utf8')
  if (rewrite.test(text)) return true
  return [...text.matchAll(localImport)].some(([, path]) =>
    rewrites(resolve(dirname(file), `${String(path)}.ts`), seen),
  )
}

void test('every test project that imports BAORI has it rewritten to the source path, as a case-sensitive file system needs', () => {
  const bare = testFiles().filter(
    (file) => placeholder.test(readFileSync(file, 'utf8')) && !rewrites(file),
  )
  assert.deepEqual(
    bare.map((file) => file.slice(testRoot.length)),
    [],
    'these import the BAORI placeholder with nothing rewriting it; only a case-insensitive disk finds the baori package that way',
  )
})
