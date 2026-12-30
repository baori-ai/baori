import assert from 'node:assert/strict'
import { type Dirent, existsSync, readFileSync, readdirSync } from 'node:fs'
import { basename, dirname, join, resolve } from 'node:path'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'

const testRoot = fileURLToPath(new URL('.', import.meta.url))
const placeholder = /from '(BAORI)'/u
const rewrite = /\.replace(All)?\(\s*'BAORI'/u
const localImport = /from '(\.{1,2}\/[^']+)\.js'/gu

/** A `tmp-*` folder under `__fixtures__` belongs to a test that may delete it while this one walks. */
const scratch = (dir: string, name: string): boolean =>
  basename(dir) === '__fixtures__' && name.startsWith('tmp-')

/** The directory's entries, or none when another test removed it after its parent was read. */
const entries = (dir: string): Dirent[] => {
  try {
    return readdirSync(dir, { withFileTypes: true })
  } catch (error) {
    if ((error as NodeJS.ErrnoException).code === 'ENOENT') return []
    throw error
  }
}

/** Every `.ts` file under the directory, never going into another test's scratch folder. */
const walk = (dir: string): string[] =>
  entries(dir).flatMap((entry) => {
    const path = join(dir, entry.name)
    if (entry.isDirectory()) return scratch(dir, entry.name) ? [] : walk(path)
    return entry.isFile() && entry.name.endsWith('.ts') ? [path] : []
  })

const testFiles = (): string[] => walk(testRoot)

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
