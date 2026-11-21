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
  'plan.json': { version, sha256: sha256Of(text) },
})

const planText = files['plan.json'] ?? ''

// @obligation AC-42
void test('AC-42: every schema is versioned, and schema-versions.json records its version and sha256', () => {
  assert.deepEqual(versionedSchemas, [
    'plan.json',
    'agent.json',
    'events.json',
    'entries.json',
    'keys.json',
  ])
  for (const name of versionedSchemas) {
    const text = files[name] ?? ''
    const version = (JSON.parse(text) as Record<string, unknown>)[VERSION_KEY]
    assert.match(String(version), /^\d+\.\d+\.\d+$/, name)
    assert.deepEqual(record[name], { version, sha256: sha256Of(text) }, name)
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
    'plan.json changed without a version bump: its sha256 differs from schema-versions.json',
  ])
  const rehashed = rowFor(changed, '1.0.0')
  assert.deepEqual(
    versionProblems({
      files: { ...files, 'plan.json': changed },
      record: rehashed,
      baseline: record,
    }),
    ['plan.json changed without a version bump: it is still 1.0.0'],
  )
})

// @obligation AC-43
void test('AC-43: a version bump with no new hash fails, naming the schema', () => {
  const bumped = withPlan(planText, '1.1.0')
  const staleHash: VersionRecords = {
    ...record,
    'plan.json': { version: '1.1.0', sha256: record['plan.json']?.sha256 ?? '' },
  }
  assert.deepEqual(versionProblems({ files: bumped, record: staleHash, baseline: record }), [
    'plan.json was bumped to 1.1.0 with no new hash: its sha256 differs from schema-versions.json',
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
