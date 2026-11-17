import assert from 'node:assert/strict'
import { copyFileSync, lstatSync, readFileSync, writeFileSync } from 'node:fs'
import { join } from 'node:path'
import { after, before, test } from 'node:test'

import type { VerifiedEntry, VerifiedPackages } from '@baori/contract'

import {
  outsideRepo,
  packed,
  repository,
  run,
  type OutsideRepo,
} from './connectors/outside-repo.js'

const NAME = '@acme/baori-connector-notes'
let good: OutsideRepo
let broken: OutsideRepo
let tarball = ''
let brokenTarball = ''
let file = ''

const listing = (...args: string[]) =>
  run('node', [join(repository, 'scripts/listing.mjs'), ...args, '--file', file], repository)
const read = (): VerifiedPackages => JSON.parse(readFileSync(file, 'utf8')) as VerifiedPackages
const ours = (): VerifiedEntry | undefined => read().packages.find(({ name }) => name === NAME)
const write = (listed: VerifiedPackages): void => {
  writeFileSync(file, JSON.stringify(listed))
}

before(() => {
  good = outsideRepo()
  broken = outsideRepo(true)
  tarball = packed(good.folder, join(good.scratch, 'submitted'))
  brokenTarball = packed(broken.folder, join(broken.scratch, 'submitted'))
  file = join(good.scratch, 'verified-packages.json')
  copyFileSync(join(repository, 'verified-packages.json'), file)
})

after(() => {
  good.drop()
  broken.drop()
})

void test('AC-3: the outside package passes its own suite as its CI would, from baori installed out of a tarball', () => {
  assert.equal(good.folder.startsWith(repository), false)
  assert.equal(lstatSync(join(good.folder, 'node_modules/baori')).isSymbolicLink(), false)
  const resolved = run(
    'node',
    ['-e', "console.log(import.meta.resolve('baori/connector'))"],
    good.folder,
  )
  assert.ok(resolved.text.includes(join(good.folder, 'node_modules/baori/dist/connector')))
  const workflow = readFileSync(join(good.folder, '.github/workflows/baori-suite.yml'), 'utf8')
  assert.match(workflow, /run: npm test\n/u)
  const own = run('npm', ['test'], good.folder)
  assert.equal(own.status, 0, own.text)
  assert.match(own.text, /pass 15/u)
})

void test('AC-4: listing:add --from the packed tarball writes a full entry, and listing:check passes', () => {
  const added = listing('add', `${NAME}@0.1.0`, '--from', tarball)
  assert.equal(added.status, 0, added.text)
  const entry = ours()
  assert.ok(entry !== undefined)
  assert.equal(entry.version, '0.1.0')
  assert.match(JSON.stringify(entry.source), /^\{"kind":"npm","integrity":"sha512-/u)
  assert.match(entry.content, /^sha256:[0-9a-f]{64}$/u)
  assert.equal(entry.result, 'pass')
  assert.deepEqual(entry.hosts, ['api.notes.example'])
  assert.deepEqual(entry.tools['add-note'], { access: 'write', scopes: ['notes:write'] })
  const checked = listing('check', '--from', tarball)
  assert.equal(checked.status, 0, checked.text)
})

void test('AC-7: the same name and version added again leaves one entry', () => {
  assert.equal(listing('add', `${NAME}@0.1.0`, '--from', tarball).status, 0)
  assert.equal(read().packages.filter(({ name }) => name === NAME).length, 1)
})

void test('AC-5: the broken twin is refused naming the failing suite check, and the file is unchanged', () => {
  const before = readFileSync(file, 'utf8')
  const refused = listing('add', `${NAME}@0.1.0`, '--from', brokenTarball)
  assert.equal(refused.status, 1)
  assert.match(refused.text, /Not listed: @acme\/baori-connector-notes\./u)
  assert.match(refused.text, /secret in output/u)
  assert.equal(readFileSync(file, 'utf8'), before)
})

void test('AC-8: a name outside the rules, in the @baori scope or clashing with a listed driver is refused before any suite', () => {
  const before = readFileSync(file, 'utf8')
  for (const [name, said] of [
    ['notes@0.1.0', /breaks the naming rules/u],
    ['@baori/connector-notes@0.1.0', /only this repository's own packages use/u],
    [
      '@other/baori-connector-slack@0.1.0',
      /clashes with the listed package @baori\/connector-slack/u,
    ],
  ] as const) {
    const refused = listing('add', name, '--from', tarball)
    assert.equal(refused.status, 1)
    assert.match(refused.text, said)
    assert.doesNotMatch(refused.text, /connector suite|secret in output/u)
  }
  assert.equal(readFileSync(file, 'utf8'), before)
})

void test('AC-6: listing:check fails naming the entry for a hand-written, edited, other-version, integrity or content entry', () => {
  const listed = read()
  const entry = ours()
  assert.equal(entry?.source.kind, 'npm')
  const others = listed.packages.filter(({ name }) => name !== NAME)
  const forged: readonly (readonly [VerifiedEntry, string, RegExp])[] = [
    [entry, brokenTarball, /secret in output/u],
    [
      { ...entry, version: '0.2.0' },
      tarball,
      /no tarball of @acme\/baori-connector-notes@0\.2\.0/u,
    ],
    [
      { ...entry, source: { kind: 'npm', integrity: `sha512-${'A'.repeat(86)}==` } },
      tarball,
      /differs/u,
    ],
    [{ ...entry, content: `sha256:${'0'.repeat(64)}` }, tarball, /differs/u],
    [{ ...entry, scopes: ['notes:read'] }, tarball, /differs/u],
  ]
  for (const [bad, from, said] of forged) {
    write({ format: 1, packages: [...others, bad] })
    const checked = listing('check', '--from', from)
    assert.equal(checked.status, 1, checked.text)
    assert.match(checked.text, new RegExp(`${NAME}@${bad.version}: `, 'u'))
    assert.match(checked.text, said)
  }
  write({ format: 1, packages: [...others, { ...entry, result: 'fail' as 'pass' }] })
  const edited = listing('check', '--from', tarball)
  assert.equal(edited.status, 1)
  assert.match(edited.text, /@acme\/baori-connector-notes@0\.1\.0: not a valid entry/u)
  write(listed)
})

void test('AC-58: reverting a listed entry leaves listing:check green and nothing else changed', () => {
  const listed = read()
  write({ ...listed, packages: listed.packages.filter(({ name }) => name !== NAME) })
  const checked = listing('check')
  assert.equal(checked.status, 0, checked.text)
  assert.deepEqual(
    read().packages.map(({ name }) => name),
    listed.packages.map(({ name }) => name).filter((name) => name !== NAME),
  )
})
