// @obligation AC-47 AC-52
import assert from 'node:assert/strict'
import { mkdirSync, mkdtempSync, readdirSync, readFileSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { dirname, join, relative, resolve } from 'node:path'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'

const example = fileURLToPath(new URL('../examples/acme-shop/agents/', import.meta.url))
const IMPORT = /(?:\bfrom\s*|\bimport\s*\(?\s*)'(\.{1,2}\/[^']+)'/g

const typescriptFiles = (root: string): string[] =>
  readdirSync(root, { withFileTypes: true, recursive: true })
    .filter((entry) => entry.isFile() && entry.name.endsWith('.ts'))
    .map((entry) => join(entry.parentPath, entry.name))
    .filter((file) => !/\/(node_modules|storage|\.baori)\//.test(file))

const existsExactly = (root: string, target: string): boolean => {
  let folder = root
  for (const part of relative(root, target).split('/')) {
    if (!readdirSync(folder).includes(part)) return false
    folder = join(folder, part)
  }
  return true
}

/** Every relative import under root that differs from the exact file names in its folders. */
const wrongImports = (root: string): string[] =>
  typescriptFiles(root).flatMap((file) =>
    [...readFileSync(file, 'utf8').matchAll(IMPORT)]
      .map(([, path = '']) => path)
      .filter((path) => !existsExactly(root, resolve(dirname(file), path.replace(/\.js$/, '.ts'))))
      .map((path) => `${relative(root, file)} imports ${path}`),
  )

void test('AC-25: every relative import in the example matches the letter case on disk', () => {
  assert.ok(typescriptFiles(example).length > 0)
  assert.deepEqual(wrongImports(example), [])
})

void test('AC-25: an import in the wrong letter case is caught on any disk', () => {
  const root = mkdtempSync(join(tmpdir(), 'import-case-'))
  try {
    writeFileSync(join(root, 'Order.ts'), 'export const order = 1\n')
    writeFileSync(join(root, 'uses.ts'), "import { order } from './order.js'\n")
    assert.deepEqual(wrongImports(root), ['uses.ts imports ./order.js'])
  } finally {
    rmSync(root, { recursive: true })
  }
})

void test('AC-47: a copy planted under storage/ or .baori/ is not read as the example source', () => {
  const root = mkdtempSync(join(tmpdir(), 'import-case-'))
  try {
    writeFileSync(join(root, 'Order.ts'), 'export const order = 1\n')
    writeFileSync(join(root, 'uses.ts'), "import { order } from './Order.js'\n")
    for (const scratch of ['storage', '.baori']) {
      mkdirSync(join(root, scratch))
      writeFileSync(join(root, scratch, 'uses.ts'), "import { order } from './order.js'\n")
    }
    assert.deepEqual(
      typescriptFiles(root)
        .map((file) => relative(root, file))
        .sort(),
      ['Order.ts', 'uses.ts'],
    )
    assert.deepEqual(wrongImports(root), [])
  } finally {
    rmSync(root, { recursive: true })
  }
})
