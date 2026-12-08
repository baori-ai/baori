import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { test } from 'node:test'

import {
  compareVersions,
  sha256Of,
  versionedSchemas,
  versionProblems,
  VERSION_KEY,
  versionedPath,
  type VersionRecords,
} from '../src/index.js'

// The launch rules (preLaunch: false): what the guard holds once the final contract-v1.0.0 is cut (AF-D164).

const read = (path: string): string => readFileSync(new URL(`../${path}`, import.meta.url), 'utf8')
const files = Object.fromEntries(versionedSchemas.map((name) => [name, read(versionedPath(name))]))
const record = JSON.parse(read('schema-versions.json')) as VersionRecords
const planText = files['plan.json'] ?? ''

const withPlan = (text: string, version = '1.0.0'): Record<string, string> => ({
  ...files,
  'plan.json': text.replace(
    /"x-baori-contract-version": "[^"]+"/,
    `"${VERSION_KEY}": "${version}"`,
  ),
})

const rowFor = (text: string, version: string): VersionRecords => ({
  ...record,
  'plan.json': { version, sha256: sha256Of(text), mark: 'published' },
})

// @obligation UE-01
void test('UE-01: after launch a schema change without a version bump fails, naming the schema', () => {
  const changed = planText.replace('"title": "Baori plan"', '"title": "Baori plan, changed"')
  const launched = { preLaunch: false }
  assert.deepEqual(
    versionProblems({ files: { ...files, 'plan.json': changed }, record, ...launched }),
    [
      'plan.json changed without a version bump: its sha256 differs from schema-versions.json. Raise its version and record the new sha256.',
    ],
  )
  const rehashed = rowFor(changed, '1.0.0')
  assert.deepEqual(
    versionProblems({
      files: { ...files, 'plan.json': changed },
      record: rehashed,
      baseline: record,
      ...launched,
    }),
    ['plan.json changed without a version bump: it is still 1.0.0. Raise its version.'],
  )
})

// @obligation UE-01
void test('UE-01: after launch a version bump with no new hash fails, naming the schema', () => {
  const bumped = withPlan(planText, '1.1.0')
  const staleHash: VersionRecords = {
    ...record,
    'plan.json': { version: '1.1.0', sha256: record['plan.json']?.sha256 ?? '', mark: 'published' },
  }
  assert.deepEqual(
    versionProblems({ files: bumped, record: staleHash, baseline: record, preLaunch: false }),
    [
      'plan.json was bumped to 1.1.0 with no new hash: its sha256 differs from schema-versions.json. Raise its version and record the new sha256.',
    ],
  )
})

// @obligation UE-01
void test('UE-01: after launch a proper bump passes, and a version that goes back fails', () => {
  const launched = { preLaunch: false }
  const bumped = withPlan(planText, '1.1.0')
  const text = bumped['plan.json'] ?? ''
  assert.deepEqual(
    versionProblems({
      files: bumped,
      record: rowFor(text, '1.1.0'),
      baseline: record,
      ...launched,
    }),
    [],
  )
  const older = withPlan(planText, '0.9.0')
  const olderText = older['plan.json'] ?? ''
  assert.deepEqual(
    versionProblems({
      files: older,
      record: rowFor(olderText, '0.9.0'),
      baseline: record,
      ...launched,
    }),
    ['plan.json went back from 1.0.0 to 0.9.0'],
  )
  assert.deepEqual(versionProblems({ files, record, baseline: {}, ...launched }), [])
  assert.ok(compareVersions('1.10.0', '1.9.9') > 0)
  assert.ok(compareVersions('1.0.0', '1.0.1') < 0)
  assert.equal(compareVersions('2.0.0', '2.0.0'), 0)
})

void test('UE-01: a version that is not semver compares as 0.0.0', () => {
  assert.equal(compareVersions('next', '0.0.0'), 0)
  assert.ok(compareVersions('0.0.1', 'draft') > 0)
  assert.ok(compareVersions('', '1.0.0') < 0)
})

// @obligation AC-4
void test('AC-4: published rows only grow', () => {
  const removed = Object.fromEntries(Object.entries(record).filter(([n]) => n !== 'plan.json'))
  const withoutFile = { ...files }
  delete withoutFile['plan.json']
  assert.deepEqual(
    versionProblems({ files: withoutFile, record: removed, baseline: record, preLaunch: false }),
    [
      'plan.json was published and its row is gone from schema-versions.json: published rows only grow. Restore its row and schema file.',
    ],
  )
  assert.deepEqual(
    versionProblems({ files, record: removed, baseline: record, preLaunch: false }),
    [
      'plan.json has no row in schema-versions.json',
      'plan.json was published and its row is gone from schema-versions.json: published rows only grow. Restore its row and schema file.',
    ],
  )
  const internal = Object.fromEntries(Object.entries(record).filter(([n]) => n !== 'brain.json'))
  const noBrain = { ...files }
  delete noBrain['brain.json']
  assert.deepEqual(
    versionProblems({ files: noBrain, record: internal, baseline: record, preLaunch: false }),
    [],
  )

  const changed = planText.replace('"title": "Baori plan"', '"title": "Baori plan, changed"')
  assert.deepEqual(
    versionProblems({
      files: { ...files, 'plan.json': changed },
      record: rowFor(changed, '1.0.0'),
      baseline: record,
      preLaunch: false,
    }),
    ['plan.json changed without a version bump: it is still 1.0.0. Raise its version.'],
  )
  const minor = withPlan(changed, '1.1.0')
  const minorText = minor['plan.json'] ?? ''
  assert.deepEqual(
    versionProblems({
      files: minor,
      record: rowFor(minorText, '1.1.0'),
      baseline: record,
      preLaunch: false,
    }),
    [],
  )
})

// @obligation AC-4
void test('AC-4: a major bump must change the id to v<major>.json', () => {
  const sameId = withPlan(planText, '2.0.0')
  const sameIdText = sameId['plan.json'] ?? ''
  assert.deepEqual(
    versionProblems({
      files: sameId,
      record: rowFor(sameIdText, '2.0.0'),
      baseline: record,
      preLaunch: false,
    }),
    [
      'plan.json is at major 2 but its $id is https://baori.ai/schema/plan.json: a major version needs its own id. Set $id to https://baori.ai/schema/plan/v2.json.',
    ],
  )
  const newId = sameIdText.replace(
    '"$id": "https://baori.ai/schema/plan.json"',
    '"$id": "https://baori.ai/schema/plan/v2.json"',
  )
  assert.notEqual(newId, sameIdText)
  assert.deepEqual(
    versionProblems({
      files: { ...files, 'plan.json': newId },
      record: rowFor(newId, '2.0.0'),
      baseline: record,
      preLaunch: false,
    }),
    [],
  )
  const caseText = files['case.json'] ?? ''
  const wrongMajor = caseText.replace('/case/v1.json', '/case/v2.json')
  assert.deepEqual(
    versionProblems({
      files: { ...files, 'case.json': wrongMajor },
      record: {
        ...record,
        'case.json': { version: '1.0.0', sha256: sha256Of(wrongMajor), mark: 'internal' },
      },
      preLaunch: false,
    }),
    [
      'case.json is at major 1 but its $id is https://baori.ai/schema/case/v2.json: a major version needs its own id. Set $id to https://baori.ai/schema/case/v1.json.',
    ],
  )
})
