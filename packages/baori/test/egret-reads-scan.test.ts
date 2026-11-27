import assert from 'node:assert/strict'
import { readdirSync, readFileSync } from 'node:fs'
import { join, relative } from 'node:path'
import { test } from 'node:test'

const packages = join(import.meta.dirname, '..', '..')
const helper = join('baori', 'src', 'egret-folder', 'read.ts')

const filesUnder = (dir: string): string[] =>
  readdirSync(dir, { withFileTypes: true }).flatMap((entry) =>
    entry.isDirectory()
      ? filesUnder(join(dir, entry.name))
      : entry.name.endsWith('.ts')
        ? [join(dir, entry.name)]
        : [],
  )

/** A string or path that names the .egret folder as a path, not a word in prose. */
const READS = /['"`][^'"`\n]*\.egret(?:[/'"`\\]|$)|['"`]\.egret['"`]|egret-folder\/read/u

void test('EF-20 no source file reads .egret without the one helper', () => {
  const offenders: string[] = []
  for (const pkg of ['baori', 'mcp']) {
    for (const file of filesUnder(join(packages, pkg, 'src'))) {
      const rel = relative(packages, file)
      if (rel === helper) continue
      const reads = readFileSync(file, 'utf8')
        .split('\n')
        .filter((line) => !/^\s*(\/\/|\*|\/\*)/u.test(line))
        .filter((line) => /\.egret\b/u.test(line) && READS.test(line))
        .filter((line) => !line.includes('egret-folder/read'))
      if (reads.length > 0) offenders.push(rel)
    }
  }
  assert.deepEqual(offenders, [], 'read .egret through src/egret-folder/read.ts only')
})

void test('EF-20 the scan itself catches a read of .egret outside the helper', () => {
  const line = "const text = readFileSync(join(root, '.egret', 'link.json'), 'utf8')"
  assert.ok(/\.egret\b/u.test(line) && READS.test(line))
})
