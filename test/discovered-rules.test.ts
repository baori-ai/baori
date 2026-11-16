import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { dirname, join } from 'node:path'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'

// The tooling checks of the rules from rules discovery rd-20261116-025342.

const root = join(dirname(fileURLToPath(import.meta.url)), '..')
const read = (path: string): string => readFileSync(join(root, path), 'utf8')

void test('AC-33: the baori package declares @standard-schema/spec ^1.1.0 and resolves 1.1.0 or later', () => {
  const manifest = JSON.parse(read('packages/baori/package.json')) as {
    dependencies: Record<string, string>
  }
  assert.equal(manifest.dependencies['@standard-schema/spec'], '^1.1.0')
  const installed = JSON.parse(read('node_modules/@standard-schema/spec/package.json')) as {
    version: string
  }
  const [major = 0, minor = 0] = installed.version.split('.').map(Number)
  assert.ok(major > 1 || (major === 1 && minor >= 1), `installed ${installed.version}`)
})

void test('AC-14: the baori API page teaches .meta() for descriptions and no .describe()', () => {
  const page = read('packages/baori/api.md')
  assert.equal(page.includes('.describe('), false)
  assert.ok(page.includes(".meta({ description: 'it looks clean' })"))
})
