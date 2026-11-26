import assert from 'node:assert/strict'
import { readFileSync, readdirSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

const sourceFolder = join(import.meta.dirname, '..', 'src')

const sourceFiles = (folder: string): string[] =>
  readdirSync(folder, { withFileTypes: true }).flatMap((entry) =>
    entry.isDirectory()
      ? sourceFiles(join(folder, entry.name))
      : entry.name.endsWith('.ts')
        ? [join(folder, entry.name)]
        : [],
  )

// @obligation UE-09
// @obligation AC-11
void test('UE-09: @baori/signer never imports packages/baori or packages/mcp', () => {
  const files = sourceFiles(sourceFolder)
  assert.ok(files.length > 5)
  for (const file of files) {
    const text = readFileSync(file, 'utf8')
    const imported = [...text.matchAll(/from\s+'([^']+)'/gu)].map((one) => one[1] ?? '')
    for (const from of imported) {
      assert.ok(
        !/^(baori|@baori\/(cli|mcp))(\/|$)/u.test(from),
        `${file} imports ${from}, which the signer must never import`,
      )
      assert.ok(!/packages\/(baori|mcp)|\.\.\/\.\.\/(baori|mcp)/u.test(from), `${file}: ${from}`)
    }
  }
})
