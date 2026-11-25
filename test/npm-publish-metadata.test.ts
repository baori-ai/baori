import assert from 'node:assert/strict'
import { readFileSync, readdirSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'

const root = fileURLToPath(new URL('..', import.meta.url))
const REPOSITORY = 'git+https://github.com/baori-ai/baori.git'

interface Manifest {
  readonly name?: string
  readonly private?: boolean
  readonly repository?: { type?: string; url?: string; directory?: string }
  readonly publishConfig?: Record<string, unknown>
}

/** Every package.json under packages/ whose name is baori or @baori/<name>. */
const manifests = (): { dir: string; manifest: Manifest }[] =>
  readdirSync(join(root, 'packages'), { withFileTypes: true })
    .filter((entry) => entry.isDirectory())
    .flatMap((entry) => {
      const dir = `packages/${entry.name}`
      try {
        const manifest = JSON.parse(
          readFileSync(join(root, dir, 'package.json'), 'utf8'),
        ) as Manifest
        return [{ dir, manifest }]
      } catch {
        return []
      }
    })
    .filter(
      ({ manifest }) => manifest.name === 'baori' || manifest.name?.startsWith('@baori/') === true,
    )

// @obligation AC-65
void test('AC-65: every public package is publishable', () => {
  const all = manifests()
  assert.ok(
    all.some(({ manifest }) => manifest.name === 'baori'),
    'the baori package is missing',
  )
  assert.ok(
    all.some(({ manifest }) => manifest.name === '@baori/contract'),
    '@baori/contract is missing',
  )
  for (const { dir, manifest } of all) {
    assert.notEqual(manifest.private, true, `${dir} is private`)
    assert.deepEqual(
      manifest.repository,
      { type: 'git', url: REPOSITORY, directory: dir },
      `${dir} names no repository`,
    )
    assert.deepEqual(
      manifest.publishConfig,
      { access: 'public', provenance: true },
      `${dir} publishConfig`,
    )
  }
})
