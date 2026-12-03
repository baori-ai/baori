// @obligation AC-9
// The Docker proofs build the baori CLI with the packages it imports, so a fresh CI checkout can build it.
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

const root = join(import.meta.dirname, '..')
const script = readFileSync(join(root, 'scripts/dockerproofs.mjs'), 'utf8')
const rootBuild = (
  JSON.parse(readFileSync(join(root, 'package.json'), 'utf8')) as {
    scripts: Record<string, string>
  }
).scripts.build

void test('AC-9: the Docker proofs run the root build, which builds the contract before the framework', () => {
  assert.match(script, /run\('npm', \['run', 'build'\]\)/u)
  assert.doesNotMatch(script, /'build', '-w', 'packages\/baori'/u)
  const contract = (rootBuild ?? '').indexOf('packages/contract')
  const framework = (rootBuild ?? '').indexOf('packages/baori')
  assert.ok(contract !== -1 && framework !== -1 && contract < framework, rootBuild)
})
