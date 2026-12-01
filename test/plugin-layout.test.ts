import assert from 'node:assert/strict'
import { existsSync, mkdtempSync, readdirSync, rmSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { after, test } from 'node:test'
import { build, fakePackages, packStandIn, pinFileOf, pinOf } from './plugin-build/harness.js'

const scratch = mkdtempSync(join(tmpdir(), 'plugin-layout-'))
after(() => {
  rmSync(scratch, { recursive: true, force: true })
})

async function builtOut(): Promise<string> {
  const tarball = packStandIn(scratch)
  const outDir = mkdtempSync(join(scratch, 'out-'))
  await build.buildPlugin({
    tarball,
    outDir,
    pinFile: pinFileOf(scratch, pinOf(tarball)),
    packagesDir: fakePackages(scratch),
    standIn: true,
  })
  return outDir
}

// @obligation AC-33
// @obligation AC-34
// @obligation AC-20
// @obligation MS-41, MS-42
void test('AC-33 AC-34: a plugin build makes exactly one folder per host, each with its host manifest', async () => {
  const dir = await builtOut()
  assert.deepEqual(
    readdirSync(dir, { withFileTypes: true })
      .filter((one) => one.isDirectory())
      .map((one) => one.name)
      .sort(),
    ['claude-code', 'codex'],
  )
  assert.ok(existsSync(join(dir, 'claude-code', '.claude-plugin', 'plugin.json')))
  assert.ok(existsSync(join(dir, 'codex', '.codex-plugin', 'plugin.json')))
})
