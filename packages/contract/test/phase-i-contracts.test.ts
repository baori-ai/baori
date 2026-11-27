import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { test } from 'node:test'

import {
  checkDraft,
  checkEnvironments,
  checkEraseReceipt,
  checkLicence,
  conformanceFixtures,
  fixtureVerdict,
  LICENCE_MAX_DAYS,
  LICENCE_PAYLOAD_TYPE,
  LICENCE_RENEW_DAYS,
  readDraft,
  readEnvironments,
  readEraseReceipt,
  readLicence,
  type Checked,
} from '../src/index.js'
import { payloadTypes } from '../src/signing/index.js'

const read = (path: string): string => readFileSync(new URL(`../${path}`, import.meta.url), 'utf8')
const json = (path: string): Record<string, unknown> =>
  JSON.parse(read(path)) as Record<string, unknown>

type Check = (value: unknown) => Checked<unknown>
const checkers: Record<string, { check: Check; read: Check }> = {
  environments: { check: checkEnvironments, read: readEnvironments },
  licence: { check: checkLicence, read: readLicence },
  'erase-receipt': { check: checkEraseReceipt, read: readEraseReceipt },
  draft: { check: checkDraft, read: readDraft },
}

const fixturesOf = (contract: string) =>
  conformanceFixtures().filter((fixture) => fixture.contract === contract)

// @obligation AC-2
void test('AC-2: every pass fixture of the four new schemas validates and every fail fixture is refused', () => {
  for (const [contract, { check, read: reader }] of Object.entries(checkers)) {
    const fixtures = fixturesOf(contract)
    assert.ok(
      fixtures.some((one) => one.kind === 'pass'),
      `${contract} has no pass fixture`,
    )
    assert.ok(
      fixtures.some((one) => one.kind === 'fail'),
      `${contract} has no fail fixture`,
    )
    for (const fixture of fixtures) {
      const label = `${contract}/${fixture.kind}/${fixture.name}`
      assert.equal(check(fixture.value).ok, fixture.expect.writer, label)
      assert.equal(reader(fixture.value).ok, fixture.expect.reader, label)
      assert.equal(
        fixtureVerdict(contract as 'draft', fixture.value, 'writer'),
        fixture.expect.writer,
      )
    }
  }
})

// @obligation AC-2
void test('AC-2: each new schema round-trips its pass fixtures through its checker unchanged', () => {
  for (const [contract, { check }] of Object.entries(checkers)) {
    for (const fixture of fixturesOf(contract).filter((one) => one.kind === 'pass')) {
      const result = check(JSON.parse(JSON.stringify(fixture.value)))
      assert.ok(result.ok, `${contract}/${fixture.name}`)
      const again = check(JSON.parse(JSON.stringify(result.value)))
      assert.ok(again.ok)
      assert.deepEqual(again.value, fixture.value)
    }
  }
})

// @obligation AC-2
void test('AC-2: picture.json takes an optional draft flag on a thing', () => {
  const thing = (json('schema/picture.json').$defs as Record<string, { properties: object }>).thing
  assert.ok(Object.keys(thing?.properties ?? {}).includes('draft'))
})

// @obligation AC-3
void test('AC-3: the licence payload type is application/vnd.baori.licence.v1+json in TS and in common.json', () => {
  assert.equal(LICENCE_PAYLOAD_TYPE, 'application/vnd.baori.licence.v1+json')
  assert.ok((payloadTypes as readonly string[]).includes(LICENCE_PAYLOAD_TYPE))
  const go = readFileSync(
    new URL('../../../runtime/internal/dsse/bundle.go', import.meta.url),
    'utf8',
  )
  assert.match(
    go,
    /PayloadTypeLicence\s+PayloadType = "application\/vnd\.baori\.licence\.v1\+json"/,
  )
})

// @obligation AC-4
void test('AC-4: state.json is internal and absent from the published list of schema-versions.json and the README', () => {
  const versions = json('schema-versions.json') as Record<string, { mark: string }>
  assert.equal(versions['state.json']?.mark, 'internal')
  const published = Object.keys(versions).filter((name) => versions[name]?.mark === 'published')
  assert.equal(published.includes('state.json'), false)
  assert.equal(versions['licence.json']?.mark, 'published')
  const readme = read('README.md')
  const set = readme.slice(
    readme.indexOf('The published set is'),
    readme.indexOf('Every other schema'),
  )
  assert.doesNotMatch(set, /`state`/)
  assert.match(readme, /`state` \(I13\.1, AF-D128:/)
})

const licence = (): Record<string, unknown> => json('conformance/licence/pass/thirty-days.json')
const days = (n: number): string =>
  new Date(Date.parse('2026-11-27T10:00:00Z') + n * 86_400_000).toISOString()

// @obligation AC-5
void test('AC-5: a licence that expires 31 days after issued_at is refused by checkLicence and readLicence', () => {
  assert.equal(LICENCE_MAX_DAYS, 30)
  assert.equal(LICENCE_RENEW_DAYS, 7)
  const late = { ...licence(), expires_at: days(31).replace('.000Z', 'Z') }
  const result = checkLicence(late)
  assert.ok(!result.ok)
  assert.equal(result.problems[0]?.path, '/expires_at')
  assert.equal(readLicence(late).ok, false)
  assert.equal(checkLicence({ ...licence(), expires_at: days(30).replace('.000Z', 'Z') }).ok, true)
})

// @obligation AC-5
void test('AC-5: a licence that expires before it is issued, or renews late, is refused', () => {
  assert.equal(checkLicence({ ...licence(), expires_at: '2026-11-27T10:00:00Z' }).ok, false)
  const lateRenew = checkLicence({ ...licence(), renew_after: '2026-12-05T10:00:00Z' })
  assert.equal(lateRenew.ok ? '' : lateRenew.problems[0]?.path, '/renew_after')
  const short = { ...licence(), expires_at: '2026-12-01T10:00:00Z' }
  assert.equal(checkLicence(short).ok, false)
  assert.equal(checkLicence({ ...licence(), doc_type: 'baori.other' }).ok, false)
  assert.equal(readLicence({ ...licence(), doc_type: 'baori.other' }).ok, false)
})
