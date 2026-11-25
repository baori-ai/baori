import assert from 'node:assert/strict'
import { execFileSync } from 'node:child_process'
import { readFileSync } from 'node:fs'
import { test } from 'node:test'

import {
  compareVersions,
  schemaVersions,
  sha256Of,
  versionedSchemas,
  versionProblems,
  VERSION_KEY,
  type VersionRecords,
} from '../src/index.js'

const read = (path: string): string => readFileSync(new URL(`../${path}`, import.meta.url), 'utf8')
const files = Object.fromEntries(versionedSchemas.map((name) => [name, read(`schema/${name}`)]))
const record = JSON.parse(read('schema-versions.json')) as VersionRecords

const gitText = (...args: string[]): string | undefined => {
  try {
    return execFileSync('git', args, { encoding: 'utf8', stdio: ['ignore', 'pipe', 'ignore'] })
  } catch {
    return undefined
  }
}

const baseline = (): VersionRecords | undefined => {
  const base = gitText('merge-base', 'HEAD', 'origin/main')?.trim()
  const text =
    base === undefined || base === ''
      ? undefined
      : gitText('show', `${base}:packages/contract/schema-versions.json`)
  return text === undefined ? undefined : (JSON.parse(text) as VersionRecords)
}

const withBaseline = (): { baseline?: VersionRecords } => {
  const found = baseline()
  return found === undefined ? {} : { baseline: found }
}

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

const publishedSet = [
  'agent.json',
  'approval-statement.json',
  'common.json',
  'entries.json',
  'events.json',
  'keys.json',
  'plan.json',
  'policy-upload.json',
  'release.json',
  'signin.json',
  'source-upload.json',
  'state.json',
  'trust-policy.json',
  ...versionedSchemas.filter((name) => name.startsWith('protocol/')),
].sort()

const markOf = (name: string): string => (publishedSet.includes(name) ? 'published' : 'internal')

const planText = files['plan.json'] ?? ''

// @obligation AC-42
void test('AC-42: every schema is versioned, and schema-versions.json records its version and sha256', () => {
  assert.equal(versionedSchemas.length, 49)
  for (const name of versionedSchemas) {
    const text = files[name] ?? ''
    const version = (JSON.parse(text) as Record<string, unknown>)[VERSION_KEY]
    assert.match(String(version), /^\d+\.\d+\.\d+$/, name)
    assert.deepEqual(record[name], { version, sha256: sha256Of(text), mark: markOf(name) }, name)
  }
  assert.deepEqual(schemaVersions, record)
  assert.deepEqual(versionProblems({ files, record, ...withBaseline() }), [])
})

// @obligation AC-42
void test('AC-42: a schema with no annotation, no row or a missing file is named', () => {
  const unannotated = { ...files, 'keys.json': '{"type":"object"}' }
  assert.deepEqual(versionProblems({ files: unannotated, record }), [
    `keys.json carries no semver ${VERSION_KEY}`,
  ])
  const broken = { ...files, 'keys.json': 'not json' }
  assert.deepEqual(versionProblems({ files: broken, record }), [
    `keys.json carries no semver ${VERSION_KEY}`,
  ])
  const noRow = Object.fromEntries(Object.entries(record).filter(([name]) => name !== 'agent.json'))
  assert.deepEqual(versionProblems({ files, record: noRow }), [
    'agent.json has no row in schema-versions.json',
  ])
  const noFile = { ...files, 'events.json': undefined }
  assert.deepEqual(versionProblems({ files: noFile, record }), ['events.json is missing'])
  assert.deepEqual(versionProblems({ files: withPlan(planText, '1.0.1'), record }), [
    'plan.json carries 1.0.1 but schema-versions.json records 1.0.0',
  ])
})

// @obligation AC-43
void test('AC-43: a schema change without a version bump fails, naming the schema', () => {
  const changed = planText.replace('"title": "Baori plan"', '"title": "Baori plan, changed"')
  assert.deepEqual(versionProblems({ files: { ...files, 'plan.json': changed }, record }), [
    'plan.json changed without a version bump: its sha256 differs from schema-versions.json. Raise its version and record the new sha256.',
  ])
  const rehashed = rowFor(changed, '1.0.0')
  assert.deepEqual(
    versionProblems({
      files: { ...files, 'plan.json': changed },
      record: rehashed,
      baseline: record,
    }),
    ['plan.json changed without a version bump: it is still 1.0.0. Raise its version.'],
  )
})

// @obligation AC-43
void test('AC-43: a version bump with no new hash fails, naming the schema', () => {
  const bumped = withPlan(planText, '1.1.0')
  const staleHash: VersionRecords = {
    ...record,
    'plan.json': { version: '1.1.0', sha256: record['plan.json']?.sha256 ?? '', mark: 'published' },
  }
  assert.deepEqual(versionProblems({ files: bumped, record: staleHash, baseline: record }), [
    'plan.json was bumped to 1.1.0 with no new hash: its sha256 differs from schema-versions.json. Raise its version and record the new sha256.',
  ])
})

// @obligation AC-43
void test('AC-43: a proper bump passes, and a version that goes back fails', () => {
  const bumped = withPlan(planText, '1.1.0')
  const text = bumped['plan.json'] ?? ''
  assert.deepEqual(
    versionProblems({ files: bumped, record: rowFor(text, '1.1.0'), baseline: record }),
    [],
  )
  const older = withPlan(planText, '0.9.0')
  const olderText = older['plan.json'] ?? ''
  assert.deepEqual(
    versionProblems({ files: older, record: rowFor(olderText, '0.9.0'), baseline: record }),
    ['plan.json went back from 1.0.0 to 0.9.0'],
  )
  assert.deepEqual(versionProblems({ files, record, baseline: {} }), [])
  assert.ok(compareVersions('1.10.0', '1.9.9') > 0)
  assert.ok(compareVersions('1.0.0', '1.0.1') < 0)
  assert.equal(compareVersions('2.0.0', '2.0.0'), 0)
})

// @obligation I1-a
void test('AC-1 I1-a: every schema file is versioned and marked, and the published set is exactly the ruled one', () => {
  assert.ok(versionedSchemas.includes('protocol/key-rotation.json'))
  assert.ok(versionedSchemas.includes('protocol/trusted-root.json'))
  assert.deepEqual(Object.keys(record).sort(), [...versionedSchemas])
  const published = Object.keys(record).filter((name) => record[name]?.mark === 'published')
  assert.deepEqual(published.sort(), publishedSet)
  for (const name of ['case.json', 'receipt.json', 'brain.json', 'picture.json', 'usage.json']) {
    assert.equal(record[name]?.mark, 'internal', name)
  }
  for (const name of versionedSchemas) {
    assert.ok(Number((record[name]?.version ?? '0').split('.')[0]) >= 1, name)
  }
})

// @obligation I1-b
void test('AC-2 I1-b: changed bytes need a new version, and the sentence says to raise it', () => {
  const name = 'protocol/sync-call.json'
  const changed = { ...files, [name]: `${files[name] ?? ''} ` }
  const problems = versionProblems({ files: changed, record })
  assert.equal(problems.length, 1)
  assert.match(problems[0] ?? '', /^protocol\/sync-call\.json changed without a version bump/)
  assert.match(problems[0] ?? '', /Raise its version/)
})

// @obligation I1-c
void test('AC-3 I1-c: a missing row or mark fails, naming the file, and the unmodified copy passes', () => {
  assert.deepEqual(versionProblems({ files, record }), [])
  const noRow = Object.fromEntries(Object.entries(record).filter(([n]) => n !== 'signin.json'))
  assert.deepEqual(versionProblems({ files, record: noRow }), [
    'signin.json has no row in schema-versions.json',
  ])
  const noMark = {
    ...record,
    'brain.json': { ...record['brain.json'], mark: undefined },
  } as unknown as VersionRecords
  assert.deepEqual(versionProblems({ files, record: noMark }), [
    'brain.json has no published or internal mark in schema-versions.json',
  ])
  const stale = { ...record, 'gone.json': { version: '1.0.0', sha256: '', mark: 'internal' } }
  assert.deepEqual(versionProblems({ files, record: stale as VersionRecords }), [
    'gone.json has a row in schema-versions.json but no schema file',
  ])
})

// @obligation AC-4
void test('AC-4: published rows only grow', () => {
  const removed = Object.fromEntries(Object.entries(record).filter(([n]) => n !== 'plan.json'))
  const withoutFile = { ...files }
  delete withoutFile['plan.json']
  assert.deepEqual(versionProblems({ files: withoutFile, record: removed, baseline: record }), [
    'plan.json was published and its row is gone from schema-versions.json: published rows only grow. Restore its row and schema file.',
  ])
  assert.deepEqual(versionProblems({ files, record: removed, baseline: record }), [
    'plan.json has no row in schema-versions.json',
    'plan.json was published and its row is gone from schema-versions.json: published rows only grow. Restore its row and schema file.',
  ])
  const internal = Object.fromEntries(Object.entries(record).filter(([n]) => n !== 'brain.json'))
  const noBrain = { ...files }
  delete noBrain['brain.json']
  assert.deepEqual(versionProblems({ files: noBrain, record: internal, baseline: record }), [])

  const changed = planText.replace('"title": "Baori plan"', '"title": "Baori plan, changed"')
  assert.deepEqual(
    versionProblems({
      files: { ...files, 'plan.json': changed },
      record: rowFor(changed, '1.0.0'),
      baseline: record,
    }),
    ['plan.json changed without a version bump: it is still 1.0.0. Raise its version.'],
  )
  const minor = withPlan(changed, '1.1.0')
  const minorText = minor['plan.json'] ?? ''
  assert.deepEqual(
    versionProblems({ files: minor, record: rowFor(minorText, '1.1.0'), baseline: record }),
    [],
  )
})

// @obligation AC-4
void test('AC-4: a major bump must change the id to v<major>.json', () => {
  const sameId = withPlan(planText, '2.0.0')
  const sameIdText = sameId['plan.json'] ?? ''
  assert.deepEqual(
    versionProblems({ files: sameId, record: rowFor(sameIdText, '2.0.0'), baseline: record }),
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
    }),
    [
      'case.json is at major 1 but its $id is https://baori.ai/schema/case/v2.json: a major version needs its own id. Set $id to https://baori.ai/schema/case/v1.json.',
    ],
  )
})

// @obligation AC-5
void test('AC-5: the README lists the published set', () => {
  const readme = read('README.md')
  const section = readme.slice(readme.indexOf('## Versions and the published set'))
  const list = section.slice(
    section.indexOf('The published set'),
    section.indexOf('Every other schema is internal'),
  )
  const published = Object.keys(record).filter((name) => record[name]?.mark === 'published')
  assert.ok(published.length > 0)
  for (const name of published) {
    const shown = name.startsWith('protocol/')
      ? 'all ten schemas under `schema/protocol/`'
      : `\`${name.replace(/\.json$/, '')}\``
    assert.ok(list.includes(shown), `the README lists ${name} as published`)
  }
  assert.equal(published.filter((name) => name.startsWith('protocol/')).length, 10)
  for (const name of ['key-rotation', 'trusted-root']) {
    assert.ok(list.includes(`\`${name}\``), `the README names protocol/${name}`)
  }
  for (const name of Object.keys(record).filter((n) => record[n]?.mark === 'internal')) {
    assert.ok(!list.includes(`\`${name.replace(/\.json$/, '')}\``), `${name} is not listed`)
  }
  assert.match(section, /supported for at least 24 months after a later major version replaces it/)
  assert.ok(section.includes('`https://baori.ai/schema/<name>/v<major>.json`'), 'the id layout')
})
