import assert from 'node:assert/strict'
import { existsSync, mkdirSync, mkdtempSync, readdirSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { after, test } from 'node:test'

interface BuildApi {
  buildPlugin(options: {
    paqadDir: string
    outDir: string
    pinFile: string
    packagesDir: string
    standIn: boolean
  }): Promise<{ version: string }>
  treeFingerprint(dir: string): string
}

const script = '../scripts/plugin-build.mjs'
const build = (await import(script)) as BuildApi
const standIn = join(import.meta.dirname, '..', 'test/__fixtures__/paqad-stand-in')
const scratch = mkdtempSync(join(tmpdir(), 'plugin-layout-'))
after(() => {
  rmSync(scratch, { recursive: true, force: true })
})

async function builtOut(): Promise<string> {
  const packages = join(scratch, 'packages')
  for (const name of ['baori', 'mcp']) {
    mkdirSync(join(packages, name, 'bin'), { recursive: true })
    mkdirSync(join(packages, name, 'dist'), { recursive: true })
    writeFileSync(join(packages, name, 'bin', 'x.js'), '')
    writeFileSync(join(packages, name, 'dist', 'index.js'), '')
    writeFileSync(join(packages, name, 'package.json'), JSON.stringify({ name, version: '1.2.3' }))
  }
  const pinFile = join(scratch, 'pin.json')
  writeFileSync(
    pinFile,
    JSON.stringify({ version: '0.0.0-stand-in', fingerprint: build.treeFingerprint(standIn) }),
  )
  const outDir = mkdtempSync(join(scratch, 'out-'))
  await build.buildPlugin({
    paqadDir: standIn,
    outDir,
    pinFile,
    packagesDir: packages,
    standIn: true,
  })
  return outDir
}

// @obligation AC-33
// @obligation AC-34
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
