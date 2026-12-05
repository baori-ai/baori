// @obligation AC-1
// @obligation AC-2
// @obligation AC-3
// @obligation AC-4
// @obligation AC-6
// @obligation AC-7
// The chained release keeps verified-packages.json in step with the versions it bumps.
import assert from 'node:assert/strict'
import { copyFileSync, mkdtempSync, readFileSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { test } from 'node:test'

import { parse } from 'yaml'

interface Entry {
  readonly name: string
  readonly version: string
  readonly source: { readonly kind: string }
}
interface Listing {
  readonly packages: Entry[]
}
interface Step {
  readonly name?: string
  readonly run?: string
}
type Run = (args: string[]) => { status: number; output: string }

const chainPath = '../scripts/paqad-chain/chain.mjs'
const { changedFiles, listedFromRepository, relist } = (await import(chainPath)) as {
  changedFiles: (result: { publish: string[]; relisted?: string[] }) => string[]
  listedFromRepository: (listing: Listing, names: string[]) => string[]
  relist: (names: string[], version: string, run: Run) => string[]
}

const root = join(import.meta.dirname, '..')
const readJson = (file: string): unknown => JSON.parse(readFileSync(join(root, file), 'utf8'))

const listing: Listing = {
  packages: [
    { name: '@baori/connector-slack', version: '0.1.0', source: { kind: 'repository' } },
    { name: '@someone/connector-x', version: '2.0.0', source: { kind: 'npm' } },
    { name: '@baori/connector-stripe', version: '0.1.0', source: { kind: 'repository' } },
  ],
}

void test('AC-1: the chain re-lists only the published packages the listing holds from this repository', () => {
  const names = [
    'baori',
    '@baori/connector-stripe',
    '@someone/connector-x',
    '@baori/connector-slack',
  ]
  assert.deepEqual(listedFromRepository(listing, names), [
    '@baori/connector-slack',
    '@baori/connector-stripe',
  ])
  assert.deepEqual(listedFromRepository(listing, ['baori', '@baori/view']), [])
})

void test('AC-1: each listed package is re-listed through listing add at the new version', () => {
  const calls: string[][] = []
  const done = relist(['@baori/connector-slack', '@baori/connector-stripe'], '0.1.2', (args) => {
    calls.push(args)
    return { status: 0, output: 'Listed.' }
  })
  assert.deepEqual(calls, [
    ['add', '@baori/connector-slack@0.1.2'],
    ['add', '@baori/connector-stripe@0.1.2'],
  ])
  assert.deepEqual(done, ['@baori/connector-slack', '@baori/connector-stripe'])
})

void test('AC-2: a failed re-list stops the chain with the listing sentence and opens no pull request', () => {
  const calls: string[][] = []
  assert.throws(
    () =>
      relist(['@baori/connector-slack', '@baori/connector-stripe'], '0.1.2', (args) => {
        calls.push(args)
        return {
          status: 1,
          output: 'Not listed: @baori/connector-slack. The suite found a problem.',
        }
      }),
    (error: unknown) => {
      assert.ok(error instanceof Error)
      assert.match(error.message, /Re-listing @baori\/connector-slack@0\.1\.2/)
      assert.match(error.message, /no pull request is opened/)
      assert.match(error.message, /The suite found a problem/)
      return true
    },
  )
  assert.equal(calls.length, 1, 'it stops at the first failure')
})

void test('AC-3: the pull request carries verified-packages.json only when the run re-listed a package', () => {
  const publish = ['packages/baori', 'packages/connector-slack']
  assert.ok(
    changedFiles({ publish, relisted: ['@baori/connector-slack'] }).includes(
      'verified-packages.json',
    ),
  )
  assert.ok(!changedFiles({ publish, relisted: [] }).includes('verified-packages.json'))
  assert.ok(!changedFiles({ publish }).includes('verified-packages.json'))
})

void test('AC-1: the release job installs and builds before the chain step, so listing add can load', () => {
  const workflow = parse(readFileSync(join(root, '.github/workflows/paqad-chain.yml'), 'utf8')) as {
    jobs: { release: { steps: Step[] } }
  }
  const steps = workflow.jobs.release.steps
  const at = (needle: string): number =>
    steps.findIndex((step) => (step.run ?? '').includes(needle))
  const chain = at('scripts/paqad-chain/chain.mjs')
  assert.ok(at('npm ci --ignore-scripts') !== -1 && at('npm ci --ignore-scripts') < chain)
  assert.ok(at('npm run build') !== -1 && at('npm run build') < chain)
})

void test('AC-4: every connector listed from this repository is listed at its package.json version', () => {
  const verified = readJson('verified-packages.json') as Listing
  const mismatched = verified.packages
    .filter((entry) => entry.source.kind === 'repository')
    .filter((entry) => {
      const dir = entry.name.replace('@baori/', 'packages/')
      return (readJson(`${dir}/package.json`) as { version: string }).version !== entry.version
    })
    .map((entry) => entry.name)
  assert.deepEqual(mismatched, [])
})

const pinPath = '../scripts/paqad-chain/pin.mjs'
const { writePinNote } = (await import(pinPath)) as {
  writePinNote: (
    file: string,
    pin: { version: string; integrity: string; fingerprint: string },
  ) => void
}

void test('AC-6: the chain rewrites the pin note to the new version, integrity and fingerprint', () => {
  const dir = mkdtempSync(join(tmpdir(), 'baori-pin-note-'))
  const file = join(dir, 'paqad-pin.md')
  copyFileSync(join(root, 'plugins/baori/paqad-pin.md'), file)
  const pin = {
    version: '9.8.7',
    integrity: `sha512-${'A'.repeat(86)}==`,
    fingerprint: `sha256:${'b'.repeat(64)}`,
  }
  writePinNote(file, pin)
  const note = readFileSync(file, 'utf8')
  assert.ok(note.includes('- Version: `9.8.7` (the npm package `paqad-ai`).'))
  assert.ok(note.includes(`- Integrity: \`${pin.integrity}\``))
  assert.ok(note.includes(`- Fingerprint: \`${pin.fingerprint}\``))
  assert.ok(note.includes('npm view paqad-ai@9.8.7 dist.integrity'))
})

void test('AC-6: a pin note without the version line stops the chain with a sentence', () => {
  const dir = mkdtempSync(join(tmpdir(), 'baori-pin-note-'))
  const file = join(dir, 'paqad-pin.md')
  writeFileSync(file, '# The Paqad pin\n')
  assert.throws(() => {
    writePinNote(file, { version: '1.0.0', integrity: 'sha512-x', fingerprint: 'sha256:y' })
  }, /has no "- Version: `\.\.\.`" line/)
})

void test('AC-7: no test holds the bundled Paqad version as a literal, so a chain bump cannot break one', () => {
  const pinned = (readJson('plugins/baori/paqad-pin.json') as { version: string }).version
  for (const file of ['test/create-bundle-config.test.ts', 'test/bundle-trackers.test.ts']) {
    assert.ok(!readFileSync(join(root, file), 'utf8').includes(`'${pinned}'`), file)
  }
})
