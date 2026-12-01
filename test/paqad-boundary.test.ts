import assert from 'node:assert/strict'
import { readdirSync, readFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

const baori = join(import.meta.dirname, '..', 'packages', 'baori')

const sourceFiles = (dir: string): string[] =>
  readdirSync(dir, { withFileTypes: true }).flatMap((entry) =>
    entry.isDirectory()
      ? sourceFiles(join(dir, entry.name))
      : /\.(ts|mts|js|mjs)$/u.test(entry.name)
        ? [join(dir, entry.name)]
        : [],
  )

const IMPORTS = /(?:from|import|require)\s*\(?\s*['"](?:node:)?paqad(?:-ai)?(?:[/'"])/u
const SPAWNS = /\b(?:spawn|spawnSync|exec|execSync|execFile|execFileSync|fork)\s*\(\s*[^)]*paqad/iu

// @obligation AC-18
void test('no baori source imports or spawns paqad and it is not a dependency', () => {
  const files = sourceFiles(join(baori, 'src'))
  assert.ok(files.length > 50)
  for (const file of files) {
    const text = readFileSync(file, 'utf8')
    assert.equal(IMPORTS.test(text), false, `${file} imports paqad`)
    assert.equal(SPAWNS.test(text), false, `${file} spawns paqad`)
  }
  const manifest = JSON.parse(readFileSync(join(baori, 'package.json'), 'utf8')) as Record<
    string,
    unknown
  >
  for (const field of [
    'dependencies',
    'devDependencies',
    'peerDependencies',
    'optionalDependencies',
  ])
    assert.equal(
      Object.keys((manifest[field] as Record<string, string> | undefined) ?? {}).includes(
        'paqad-ai',
      ),
      false,
      `${field} lists paqad-ai`,
    )
})

// @obligation AC-18
void test('the boundary check sees an import and a spawn when one is planted', () => {
  assert.ok(IMPORTS.test("import { x } from 'paqad-ai'"))
  assert.ok(IMPORTS.test("const x = require('paqad-ai/bin')"))
  assert.ok(SPAWNS.test("spawn('paqad-ai', ['stage'])"))
  assert.ok(SPAWNS.test('execFileSync("paqad", [])'))
  assert.equal(IMPORTS.test("import { x } from './paqad/files.js'"), false)
})
