import assert from 'node:assert/strict'
import { mkdirSync, readFileSync, rmSync, writeFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

import { checkRelease } from '@baori/contract'
import { digestOf } from '@baori/contract/signing'

import { localPolicy, nameOf, pinnedProject, projectPath } from '../src/release/identity.js'
import { runRelease } from '../src/release/run-release.js'
import { authorsOf, peopleOf, peoplePath } from '../src/release/source/authors.js'
import { gitAt } from '../src/release/source/git.js'
import { ulidOf } from '../src/release/ulid.js'
import { shipStateOf } from '../src/release/write.js'
import { fixedClock, git, sameBytes } from './release/release-support.js'
import { runIn, scratchProject } from './release/release-projects.js'

type Coded = Error & { code?: string }
const coded = (code: string, text?: RegExp) => (error: Coded) =>
  error.code === code && (text === undefined || text.test(error.message))

const write = (root: string, path: string, text: string): void => {
  mkdirSync(join(root, path, '..'), { recursive: true })
  writeFileSync(join(root, path), text)
}

// @obligation AC-20
void test('AC-20: the pinned project is created once with a new id and the sentence to commit it', () => {
  const scratch = scratchProject()
  try {
    rmSync(join(scratch.root, projectPath))
    const said: string[] = []
    const creating = {
      clock: fixedClock,
      random: sameBytes,
      say: (line: string) => said.push(line),
    }
    const made = pinnedProject(scratch.root, creating)
    assert.match(made.id, /^P-[0-9A-HJKMNP-TV-Z]{26}$/u)
    assert.equal(made.name, 'refund-helper')
    assert.match(said[0] ?? '', /Commit it/u)
    assert.deepEqual(pinnedProject(scratch.root, creating), made)
    assert.equal(said.length, 1)
    write(scratch.root, projectPath, '{"id":"P-1"}')
    assert.throws(() => pinnedProject(scratch.root, creating), coded('release-input-broken'))
    write(scratch.root, projectPath, 'not json')
    assert.throws(
      () => pinnedProject(scratch.root, creating),
      coded('release-input-broken', /not JSON/u),
    )
  } finally {
    scratch.drop()
  }
})

// @obligation AC-20
void test('AC-20: a release name is made from any project name, and a name with no letter is refused', () => {
  assert.equal(nameOf('Acme Shop!'), 'acme-shop-')
  assert.equal(nameOf('42 Refunds'), 'refunds')
  assert.throws(() => nameOf('123'), coded('release-input-broken'))
})

// @obligation AC-20
void test('AC-20: the trust policy digest is of its exact bytes; a missing or broken policy is refused', () => {
  const scratch = scratchProject()
  try {
    assert.equal(localPolicy(scratch.root).digest, scratch.policy)
    const file = '.baori/trust/trust-policy.json'
    write(scratch.root, file, '{}')
    assert.throws(
      () => localPolicy(scratch.root),
      coded('release-input-broken', /trust policy schema/u),
    )
    rmSync(join(scratch.root, file))
    assert.throws(
      () => localPolicy(scratch.root),
      coded('release-no-trust-policy', /Egret's client/u),
    )
  } finally {
    scratch.drop()
  }
})

// @obligation AC-20
void test('AC-20: authors become person ids through the people map and an email never enters the release', async () => {
  const scratch = scratchProject()
  try {
    assert.deepEqual(peopleOf(scratch.root), {})
    const person = '01J8A2B3C4D5E6F7G8H9J0K1M2'
    const people = { [digestOf(Buffer.from('made.up@example.test'))]: person }
    const map = { schema_version: '1.0.0', doc_type: 'baori.people-map', people }
    write(scratch.root, peoplePath, JSON.stringify(map))
    const emails = [' Made.Up@Example.test ', 'other@example.test', 'other@example.test']
    assert.deepEqual(authorsOf(emails, peopleOf(scratch.root)), { persons: [person], unmatched: 1 })
    const { folder } = await runRelease(runIn(scratch))
    const text = readFileSync(join(folder, 'release.json'), 'utf8')
    assert.ok(!text.includes('@example'))
    const release = checkRelease(JSON.parse(text))
    assert.ok(release.ok)
    assert.deepEqual(release.value.source.authors, { persons: [person], unmatched: 0 })
    write(scratch.root, peoplePath, '{"people": 1}')
    assert.throws(() => peopleOf(scratch.root), coded('release-input-broken'))
    write(scratch.root, peoplePath, '{')
    assert.throws(() => peopleOf(scratch.root), coded('release-input-broken', /not JSON/u))
  } finally {
    scratch.drop()
  }
})

// @obligation AC-20
void test('AC-20: git gives the commit, the https origin with no user info, and refuses a folder with no commit', () => {
  const scratch = scratchProject()
  try {
    const repo = gitAt(scratch.root)
    assert.match(repo.commit(), /^[0-9a-f]{40}$/u)
    assert.equal(repo.dirty(), false)
    assert.equal(repo.remote(), undefined)
    git(scratch.root, 'remote', 'add', 'origin', 'https://git.example/shop.git')
    assert.equal(repo.remote(), 'https://git.example/shop.git')
    git(scratch.root, 'remote', 'set-url', 'origin', 'https://someone:pw@git.example/shop.git')
    assert.equal(repo.remote(), undefined)
    assert.deepEqual(repo.authors('f'.repeat(40)), ['made.up@example.test'])
    assert.deepEqual(repo.authors(repo.commit()), [])
    rmSync(join(scratch.root, '.git'), { recursive: true })
    assert.throws(
      () => gitAt(scratch.root).commit(),
      coded('release-no-git', /Commit the project/u),
    )
  } finally {
    scratch.drop()
  }
})

// @obligation AC-20
void test('AC-20: a ULID needs ten bytes and keeps its time in the first ten characters', () => {
  assert.equal(ulidOf(0, new Uint8Array(10)), '0'.repeat(26))
  assert.equal(ulidOf(fixedClock().getTime(), sameBytes(10)).length, 26)
  assert.throws(() => ulidOf(0, new Uint8Array(9)), RangeError)
})

// @obligation AC-20
void test('AC-20: a previous release.json that is not C8 is refused with the file it names', () => {
  const scratch = scratchProject()
  try {
    write(scratch.root, '.baori/ship/1/release.json', '{}')
    write(scratch.root, '.baori/ship/notes/x', '')
    const dir = join(scratch.root, '.baori/ship')
    assert.throws(
      () => shipStateOf(dir, dir),
      coded('release-input-broken', /ship\/1\/release\.json/u),
    )
    write(scratch.root, '.baori/ship/1/release.json', '{')
    assert.throws(() => shipStateOf(dir, dir), coded('release-input-broken'))
  } finally {
    scratch.drop()
  }
})
