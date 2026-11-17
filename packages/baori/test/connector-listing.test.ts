import assert from 'node:assert/strict'
import { cpSync, mkdirSync, mkdtempSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { after, test } from 'node:test'

import { checkVerified, type VerifiedEntry, type VerifiedPackages } from '@baori/contract'

import {
  contentHash,
  entryOf,
  listingEntry,
  listingText,
  rules,
  staleProblem,
  submissionProblem,
  withEntry,
} from '../src/connector/index.js'
import { olderThan } from '../src/connector/listing/listing-file.js'
import { packagesFolder } from './connectors/suite-support.js'

const scratch = mkdtempSync(join(tmpdir(), 'baori-listing-'))
const ours = { kind: 'repository' } as const
const npm = { kind: 'npm', integrity: `sha512-${'B'.repeat(86)}==` } as const
const empty: VerifiedPackages = { format: 1, packages: [] }

after(() => {
  rmSync(scratch, { recursive: true, force: true })
})

const copy = (name: string): string => {
  const folder = join(scratch, `${name}-${String(Math.random()).slice(2)}`)
  cpSync(join(packagesFolder, name), folder, { recursive: true })
  return folder
}

const entry = (name: string, version = '1.0.0'): VerifiedEntry => ({
  name,
  version,
  source: npm,
  content: `sha256:${'c'.repeat(64)}`,
  suite: 4,
  result: 'pass',
  hosts: [],
  scopes: [],
  tools: {},
})

void test('AC-4: a passing package gives an entry with its hosts, scopes and each tool read or write', async () => {
  const listed = await listingEntry(join(packagesFolder, 'sound'), ours)
  assert.ok('entry' in listed)
  assert.equal(checkVerified({ format: 1, packages: [listed.entry] }).ok, true)
  assert.deepEqual(listed.entry.tools, {
    'create-note': { access: 'write', scopes: ['notes:write'] },
    'get-note': { access: 'read', scopes: ['notes:read'] },
  })
  assert.deepEqual(listed.entry.hosts, ['api.notes.example'])
  assert.equal(listed.entry.result, 'pass')
})

void test('AC-5: a package with any finding gives no entry, only the failed checks', async () => {
  const listed = await listingEntry(join(packagesFolder, 'write-unmarked'), npm)
  assert.ok('findings' in listed)
  assert.ok(listed.findings.some(({ rule }) => rule === rules.write))
})

void test('AC-64: an MCP-backed entry records the server version and every tool hash from its pin', () => {
  const made = entryOf(join(packagesFolder, 'mcp-tracker'), ours)
  assert.ok(made.mcp !== undefined)
  assert.equal(made.mcp.protocol, '2025-06-18')
  assert.deepEqual(Object.keys(made.mcp.tools), ['create-issue', 'search-issues'])
  assert.deepEqual(made.tools['search-issues'], { access: 'read', scopes: ['issues:read'] })
  assert.deepEqual(made.tools['create-issue'], { access: 'write', scopes: ['issues:write'] })
  assert.equal(checkVerified({ format: 1, packages: [made] }).ok, true)
})

void test('AC-6: the content hash follows every shipped file, and nothing the package does not ship', () => {
  const folder = copy('sound')
  const first = contentHash(folder)
  writeFileSync(join(folder, 'notes.txt'), 'not shipped')
  assert.equal(contentHash(folder), first)
  writeFileSync(join(folder, 'README.md'), 'shipped')
  assert.notEqual(contentHash(folder), first)
  const listing = join(folder, 'package.json')
  writeFileSync(listing, JSON.stringify({ name: 'x', files: ['fake.js', 'gone.js'] }))
  assert.match(contentHash(folder), /^sha256:[0-9a-f]{64}$/u)
  mkdirSync(join(folder, 'lib/node_modules'), { recursive: true })
  writeFileSync(join(folder, 'lib/a.js'), 'a')
  writeFileSync(join(folder, 'lib/node_modules/b.js'), 'b')
  writeFileSync(listing, JSON.stringify({ name: 'x', files: ['lib'] }))
  const withLib = contentHash(folder)
  writeFileSync(join(folder, 'lib/node_modules/b.js'), 'changed')
  assert.equal(contentHash(folder), withLib)
  writeFileSync(join(folder, 'lib/a.js'), 'changed')
  assert.notEqual(contentHash(folder), withLib)
})

void test('AC-8: a name outside the naming rules or in the @baori scope from outside is refused before any suite run', () => {
  assert.match(String(submissionProblem('notes', npm, empty)), /breaks the naming rules/u)
  assert.match(
    String(submissionProblem('@acme/connector-notes', npm, empty)),
    /@<scope>\/baori-connector-<name>/u,
  )
  assert.match(
    String(submissionProblem('@baori/connector-notes', npm, empty)),
    /only this repository's own/u,
  )
  assert.equal(submissionProblem('@baori/connector-notes', ours, empty), undefined)
})

void test('AC-8: a driver id a first-party or another author already holds is refused naming the clash', () => {
  const listed = withEntry(empty, entry('@baori/connector-slack'))
  const clash = String(submissionProblem('@acme/baori-connector-slack', npm, listed))
  assert.match(clash, /clashes with the listed package @baori\/connector-slack/u)
  const theirs = withEntry(empty, entry('@other/baori-connector-notes'))
  assert.match(String(submissionProblem('@acme/baori-connector-notes', npm, theirs)), /@other/u)
  assert.equal(submissionProblem('@other/baori-connector-notes', npm, theirs), undefined)
})

void test('AC-7: the same version again leaves one entry, a newer one replaces it, and an older one is refused', () => {
  const first = withEntry(empty, entry('@acme/baori-connector-notes', '1.2.0'))
  const again = withEntry(first, entry('@acme/baori-connector-notes', '1.2.0'))
  assert.equal(again.packages.length, 1)
  const newer = entry('@acme/baori-connector-notes', '1.10.0')
  assert.equal(staleProblem(newer, again), undefined)
  assert.equal(withEntry(again, newer).packages[0]?.version, '1.10.0')
  assert.match(String(staleProblem(entry('@acme/baori-connector-notes', '1.1.9'), again)), /older/u)
  assert.equal(staleProblem(entry('@acme/baori-connector-other'), again), undefined)
  assert.equal(olderThan('2.0.0-beta.1', '2.0.0'), false)
})

void test('AC-7: the listing stays sorted by name and its text is the same for the same listing', () => {
  const both = withEntry(
    withEntry(empty, entry('@z/baori-connector-b')),
    entry('@a/baori-connector-a'),
  )
  assert.deepEqual(
    both.packages.map(({ name }) => name),
    ['@a/baori-connector-a', '@z/baori-connector-b'],
  )
  assert.equal(listingText(both), listingText(structuredClone(both)))
  assert.ok(listingText(both).endsWith('}\n'))
})
