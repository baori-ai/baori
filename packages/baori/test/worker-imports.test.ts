import assert from 'node:assert/strict'
import { readdirSync, readFileSync } from 'node:fs'
import { dirname, join, relative, resolve } from 'node:path'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'

const src = fileURLToPath(new URL('../src/', import.meta.url))
const front = join(src, 'worker')
const sealed = join(front, 'sealed')
const importLine =
  /^\s*(?:import|export)\b[^'"]*from\s+['"]([^'"]+)['"]|\bimport\s*\(\s*['"]([^'"]+)['"]/gm

const filesIn = (dir: string, deep: boolean): string[] =>
  readdirSync(dir, { withFileTypes: true, recursive: deep })
    .filter((entry) => entry.isFile() && entry.name.endsWith('.ts'))
    .map((entry) => join(entry.parentPath, entry.name))

function importsOf(file: string): string[] {
  const code = readFileSync(file, 'utf8')
  return [...code.matchAll(importLine)]
    .map(([, from, dynamic]) => from ?? dynamic ?? '')
    .filter((from) => from.startsWith('.'))
    .map((from) => relative(src, resolve(dirname(file), from)))
}

void test('AC-8: no file directly under src/worker imports the sealed code, the project loader or the compiler', () => {
  const files = filesIn(front, false)
  assert.ok(files.length > 5)
  for (const file of files) {
    for (const target of importsOf(file)) {
      assert.ok(!target.startsWith('worker/sealed/'), `${file} imports ${target}`)
      assert.notEqual(target, 'project/load-project.js', `${file} imports ${target}`)
      assert.ok(!target.startsWith('compile/'), `${file} imports ${target}`)
    }
  }
})

void test('AC-8: the sealed code imports from the compiler only the proxy and the purity seal', () => {
  const files = filesIn(sealed, true)
  assert.ok(files.length > 5)
  const allowed = new Set(['compile/evaluate/proxy.js', 'compile/evaluate/purity.js'])
  for (const file of files) {
    for (const target of importsOf(file).filter((path) => path.startsWith('compile/'))) {
      assert.ok(allowed.has(target), `${file} imports ${target}`)
    }
  }
})
