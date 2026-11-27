import assert from 'node:assert/strict'
import { createHash } from 'node:crypto'
import { readFileSync } from 'node:fs'
import { test } from 'node:test'

import {
  checkApprovalStatement,
  checkAttackLibrary,
  checkCaseTest,
  checkPeopleMap,
  checkProject,
  checkRelease,
  checkSignerReply,
  checkSignerRequest,
  conformanceFixtures,
  fixtureVerdict,
  readApprovalStatement,
  readAttackLibrary,
  readCaseTest,
  readPeopleMap,
  readProject,
  readSignerReply,
} from '../src/index.js'
import { loadSchema, newAjv } from '../src/validate.js'

type Json = Record<string, unknown>
const read = (path: string): string => readFileSync(new URL(`../${path}`, import.meta.url), 'utf8')
const readJson = (path: string): Json => JSON.parse(read(path)) as Json
const rows = readJson('schema-versions.json') as Record<string, Json>

const bumped: Record<string, string> = {
  'approval-statement.json': '1.0.0',
  'policy-upload.json': '1.0.0',
  'case-test.json': '1.0.0',
  'attack-library.json': '1.0.0',
  'signer-helper.json': '1.0.0',
  'project.json': '1.0.0',
  'people-map.json': '1.0.0',
  'erase-request.json': '1.0.0',
  'release.json': '1.0.0',
  'common.json': '1.0.0',
  'protocol/desired-state.json': '1.0.0',
  'protocol/sync-reply.json': '1.0.0',
  'protocol/observed-state.json': '1.0.0',
}
const published = new Set([
  'approval-statement.json',
  'policy-upload.json',
  'release.json',
  'common.json',
])

// @obligation AC-34
void test('AC-34: every new and bumped schema row records the version and sha256 of its bytes', () => {
  for (const [name, version] of Object.entries(bumped)) {
    const text = read(`schema/${name}`)
    assert.equal((JSON.parse(text) as Json)['x-baori-contract-version'], version, name)
    const mark = published.has(name) || name.startsWith('protocol/') ? 'published' : 'internal'
    assert.deepEqual(
      rows[name],
      { version, sha256: createHash('sha256').update(text).digest('hex'), mark },
      name,
    )
  }
})

const egretChain = [
  'approval-statement',
  'policy-upload',
  'case-test',
  'attack-library',
  'signer-helper',
  'project',
  'people-map',
  'erase-request',
]

// @obligation AC-34
void test('AC-34: every new contract has pass and fail fixtures and each gets its expected verdicts', () => {
  const fixtures = conformanceFixtures()
  for (const contract of egretChain) {
    const own = fixtures.filter((one) => one.contract === contract)
    assert.ok(
      own.some((one) => one.kind === 'pass'),
      `${contract} has a pass fixture`,
    )
    assert.ok(
      own.some((one) => one.kind === 'fail'),
      `${contract} has a fail fixture`,
    )
  }
  for (const one of fixtures) {
    const where = `${one.contract}/${one.kind}/${one.name}`
    assert.equal(fixtureVerdict(one.contract, one.value, 'writer'), one.expect.writer, where)
    assert.equal(fixtureVerdict(one.contract, one.value, 'reader'), one.expect.reader, where)
  }
})

// @obligation AC-34
void test('AC-34: every older release fixture still passes release 1.0.0, and authors hold person ids only', () => {
  const releases = conformanceFixtures().filter((one) => one.contract === 'release')
  for (const one of releases.filter((fixture) => fixture.kind === 'pass')) {
    assert.ok(checkRelease(one.value).ok, one.name)
  }
  const withAuthors = releases.find((one) => one.name === 'with-authors')?.value as Json
  const source = withAuthors.source as Json
  assert.deepEqual(Object.keys(source.authors as Json).sort(), ['persons', 'unmatched'])
  const email = releases.find((one) => one.name === 'author-email')
  assert.equal(checkRelease(email?.value).ok, false)
})

// @obligation AC-34
void test('AC-34: an approval train holds one to twenty unique digests', () => {
  const statement = readJson('conformance/approval-statement/pass/one-release.json')
  const digest = (n: number): string => `sha256:${n.toString(16).padStart(64, '0')}`
  const train = (count: number): Json => ({
    ...statement,
    releases: Array.from({ length: count }, (_, n) => digest(n)),
  })
  assert.ok(checkApprovalStatement(train(20)).ok)
  assert.equal(checkApprovalStatement(train(0)).ok, false)
  assert.equal(checkApprovalStatement(train(21)).ok, false)
  assert.equal(checkApprovalStatement({ ...statement, releases: [digest(1), digest(1)] }).ok, false)
})

// @obligation AC-34
void test('AC-34: the presence helper protocol is strict on replies and never carries a private key', () => {
  const reply = readJson('conformance/signer-helper/pass/signature-reply.json')
  assert.ok(checkSignerReply(reply).ok)
  assert.equal(checkSignerReply({ ...reply, private_key_base64: 'AAAA' }).ok, false)
  assert.ok(
    readSignerReply({ ...reply, later_field: 1 }).ok,
    'a tolerant reader accepts a later field',
  )
  const request = readJson('conformance/signer-helper/pass/sign-request.json')
  assert.ok(checkSignerRequest(request).ok)
  assert.equal(checkSignerReply(request).ok, false, 'a request is not a reply')
  assert.equal(checkSignerRequest(reply).ok, false, 'a reply is not a request')
})

// @obligation AC-34
void test('AC-34: the laptop files validate their pass fixtures through their check functions', () => {
  assert.ok(checkCaseTest(readJson('conformance/case-test/pass/frozen.json')).ok)
  assert.ok(checkAttackLibrary(readJson('conformance/attack-library/pass/baori-attacks.json')).ok)
  assert.ok(checkProject(readJson('conformance/project/pass/project.json')).ok)
  assert.ok(checkPeopleMap(readJson('conformance/people-map/pass/two-people.json')).ok)
})

// @obligation AC-34
void test('AC-34: each read function of a new contract accepts a later field its check function refuses', () => {
  const pairs: [
    string,
    (value: unknown) => { ok: boolean },
    (value: unknown) => { ok: boolean },
  ][] = [
    ['approval-statement/pass/one-release', checkApprovalStatement, readApprovalStatement],
    ['case-test/pass/frozen', checkCaseTest, readCaseTest],
    ['attack-library/pass/baori-attacks', checkAttackLibrary, readAttackLibrary],
    ['project/pass/project', checkProject, readProject],
    ['people-map/pass/two-people', checkPeopleMap, readPeopleMap],
  ]
  for (const [path, check, readIt] of pairs) {
    const later = { ...readJson(`conformance/${path}.json`), added_in_a_later_minor: true }
    assert.equal(check(later).ok, false, path)
    assert.ok(readIt(later).ok, path)
  }
})

const protocolCheck = (name: string): ((value: unknown) => boolean) => {
  const ajv = newAjv()
  ajv.addSchema(loadSchema('common.json'))
  const check = ajv.compile(loadSchema(`protocol/${name}.json`))
  return (value) => check(value)
}

// @obligation AC-34
void test('AC-34: observed state holds the policy counts and the sync reply carries no bundle', () => {
  const observed = protocolCheck('observed-state')
  assert.ok(observed(readJson('conformance/samples/observed-state.json')), 'the 1.0.0 sample')
  assert.ok(observed(readJson('conformance/samples/observed-state-policy-counts.json')))
  assert.equal(
    observed(readJson('conformance/samples/fail/observed-state-counts-as-string.json')),
    false,
    'a string in counts fails',
  )
  assert.ok(
    observed(readJson('conformance/samples/observed-state-break-glass.json')),
    'expired and break glass',
  )
  assert.equal(
    observed(readJson('conformance/samples/fail/observed-state-break-glass-as-string.json')),
    false,
    'a string in the break glass warning fails',
  )
  const reply = protocolCheck('sync-reply')
  assert.ok(reply(readJson('conformance/samples/sync-reply.json')), 'the 1.0.0 sample')
  assert.equal(reply(readJson('conformance/samples/fail/sync-reply-carrying-desired.json')), false)
})

// @obligation AC-51
void test('AC-51: a desired state names the server it is for, as the 64 hex id the connector prints', () => {
  const desired = protocolCheck('desired-state')
  const sample = readJson('conformance/samples/desired-state.json') as Record<string, unknown>
  assert.ok(desired(sample), 'the sample names its server')
  const { server: named, ...unnamed } = sample
  assert.equal(named, '5e'.repeat(32))
  assert.equal(desired(unnamed), false, 'a desired state with no server fails')
  for (const server of [
    '5E'.repeat(32),
    '5e'.repeat(31),
    `${'5e'.repeat(16)} ${'5e'.repeat(15)}`,
    '',
  ]) {
    assert.equal(desired({ ...sample, server }), false, `the server ${server} fails`)
  }
})

// @obligation AC-34
void test('AC-34: desired state leaves image_digest out for a source target and refuses an empty one', () => {
  const desired = protocolCheck('desired-state')
  const image = readJson('conformance/samples/desired-state.json')
  assert.ok(desired(image), 'an image target names its digest')
  const { image_digest: dropped, ...source } = image as Record<string, unknown>
  assert.equal(typeof dropped, 'string')
  assert.deepEqual(
    readJson('conformance/samples/desired-state-source-target.json'),
    source,
    'the source sample is the image sample without its digest',
  )
  assert.ok(desired(source), 'a source target has no image digest')
  assert.equal(
    desired(readJson('conformance/samples/fail/desired-state-empty-image-digest.json')),
    false,
    'an empty image digest fails',
  )
  assert.equal(
    desired({ ...source, image_digest: 'latest' }),
    false,
    'a present digest is a digest',
  )
})

// @obligation AC-34
void test('AC-34: a first release may name up to 1000 matched persons, as many as a long history holds', () => {
  const base = JSON.parse(
    readFileSync(new URL('../conformance/release/pass/with-authors.json', import.meta.url), 'utf8'),
  ) as { source: Record<string, unknown> }
  const ids = (count: number): string[] =>
    Array.from({ length: count }, (_, at) => `01M8A${String(at).padStart(21, '0')}`)
  const withPersons = (count: number): unknown => ({
    ...base,
    source: { ...base.source, authors: { persons: ids(count), unmatched: 0 } },
  })
  assert.equal(checkRelease(withPersons(150)).ok, true)
  assert.equal(checkRelease(withPersons(1000)).ok, true)
  assert.equal(checkRelease(withPersons(1001)).ok, false)
})
