import assert from 'node:assert/strict'
import { test } from 'node:test'
import { pathToFileURL } from 'node:url'
import { join } from 'node:path'

interface Pins {
  version: string
  tag: string
  packages: Record<string, { version: string; file: string; sha256: string }>
}
interface Oci {
  referenceFor(pins: Pins): string
  annotationsFor(pins: Pins): Record<string, string>
  pushArgs(pins: Pins, dir?: string): string[]
  refuseExisting(pins: Pins, exists: boolean): void
  manifestExists(
    reference: string,
    run: (command: string, args: string[]) => { status: number; stderr: string },
  ): boolean
}

const oci = (await import(
  pathToFileURL(join(import.meta.dirname, '..', 'scripts/contract-pack/oci.mjs')).href
)) as Oci

const sha = 'a'.repeat(64)
const pins: Pins = {
  version: '1.0.0',
  tag: 'contract-v1.0.0',
  packages: {
    '@baori/contract': { version: '1.0.0', file: 'baori-contract-1.0.0.tgz', sha256: sha },
  },
}

// @obligation AC-56 I4-d
void test('I4-d AC-56: the artifact lands at ghcr.io/baori-ai/contract:<version> with the tag and sha256 annotated', () => {
  assert.equal(oci.referenceFor(pins), 'ghcr.io/baori-ai/contract:1.0.0')
  const annotations = oci.annotationsFor(pins)
  assert.equal(annotations['ai.baori.contract.tag'], 'contract-v1.0.0')
  assert.equal(annotations['ai.baori.contract.sha256'], sha)
  const args = oci.pushArgs(pins, 'out')
  assert.deepEqual(args.slice(0, 2), ['push', 'ghcr.io/baori-ai/contract:1.0.0'])
  assert.ok(args.includes(`ai.baori.contract.sha256=${sha}`))
  assert.ok(args.some((arg) => arg.startsWith('out/baori-contract-1.0.0.tgz:')))
  assert.ok(args.some((arg) => arg.startsWith('out/pins.json:')))
})

// @obligation AC-56 I4-d
void test('AC-56: a release candidate tag lands at its rc reference, never at the bare version', () => {
  const rc: Pins = { ...pins, tag: 'contract-v1.0.0-rc.2' }
  assert.equal(oci.referenceFor(rc), 'ghcr.io/baori-ai/contract:1.0.0-rc.2')
  assert.deepEqual(oci.pushArgs(rc, 'out').slice(0, 2), [
    'push',
    'ghcr.io/baori-ai/contract:1.0.0-rc.2',
  ])
  assert.throws(() => {
    oci.refuseExisting(rc, true)
  }, /ghcr\.io\/baori-ai\/contract:1\.0\.0-rc\.2 is already in the registry/)
})

// @obligation AC-56 I4-d
void test('AC-56: a version already present is refused by name', () => {
  assert.throws(() => {
    oci.refuseExisting(pins, true)
  }, /ghcr\.io\/baori-ai\/contract:1\.0\.0 is already in the registry/)
  assert.doesNotThrow(() => {
    oci.refuseExisting(pins, false)
  })
  assert.equal(
    oci.manifestExists('r', () => ({ status: 1, stderr: 'manifest unknown: not found' })),
    false,
  )
  assert.equal(
    oci.manifestExists('r', () => ({ status: 0, stderr: '' })),
    true,
  )
  assert.throws(
    () => oci.manifestExists('r', () => ({ status: 1, stderr: 'denied' })),
    /could not look up/,
  )
})

// @obligation AC-56 I4-d
void test('AC-56: pins.json without the contract package is refused with the fix', () => {
  assert.throws(() => oci.annotationsFor({ ...pins, packages: {} }), /npm run contract:pack first/)
})
