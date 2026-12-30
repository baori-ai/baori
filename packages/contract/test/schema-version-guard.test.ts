import assert from 'node:assert/strict'
import { execFileSync } from 'node:child_process'
import { readdirSync, readFileSync } from 'node:fs'
import { test } from 'node:test'

import {
  dataSchemaOf,
  LAUNCH_TAG,
  launchProblems,
  PRE_LAUNCH,
  PRE_LAUNCH_VERSION,
  schemaVersions,
  sha256Of,
  versionedSchemas,
  versionProblems,
  VERSION_KEY,
  versionedPath,
  type VersionRecords,
} from '../src/index.js'

const read = (path: string): string => readFileSync(new URL(`../${path}`, import.meta.url), 'utf8')
const files = Object.fromEntries(versionedSchemas.map((name) => [name, read(versionedPath(name))]))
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
  'code-settings.json',
  'common.json',
  'config-upload.json',
  'config-version.json',
  'connector.json',
  'crypto/crypto-suite.json',
  'crypto/crypto-suite.schema.json',
  'desired-upload.json',
  'enrol-request.json',
  'entries.json',
  'events.json',
  'keys.json',
  'licence.json',
  'location-request.json',
  'location-upload.json',
  'slice-policy.json',
  'people-document.json',
  'people-upload.json',
  'plan.json',
  'policy-upload.json',
  'pull-request.json',
  'release.json',
  'rollback-request.json',
  'run-log-read.json',
  'run-log.json',
  'signin.json',
  'source-upload.json',
  'trust-policy.json',
  'trusted-root-upload.json',
  'view-link.json',
  ...versionedSchemas.filter((name) => name.startsWith('protocol/')),
].sort()

const markOf = (name: string): string => (publishedSet.includes(name) ? 'published' : 'internal')

const planText = files['plan.json'] ?? ''

// Pre-launch mode (AF-D164): every contract changes in place at 1.0.0 until launch. The version-bump tests that held
// AC-43 ("a schema change needs a version bump", "a bump with no new hash", "a version that goes back fails") are
// retired before launch: they run below in launch mode (preLaunch: false) under UE-01, and AC-43 is no longer claimed.

const launchTag = (): boolean => (gitText('tag', '--list', LAUNCH_TAG) ?? '').trim() !== ''

// @obligation UE-01
// @obligation AC-42
void test('UE-01 AC-42: every schema is 1.0.0, and schema-versions.json records its version and sha256', () => {
  assert.equal(PRE_LAUNCH, true)
  assert.equal(versionedSchemas.length, 74)
  for (const name of versionedSchemas) {
    const text = files[name] ?? ''
    const owner = files[dataSchemaOf(name) ?? name] ?? text
    const version = (JSON.parse(owner) as Record<string, unknown>)[VERSION_KEY]
    assert.equal(version, '1.0.0', name)
    assert.deepEqual(record[name], { version, sha256: sha256Of(text), mark: markOf(name) }, name)
  }
  assert.deepEqual(schemaVersions, record)
  assert.deepEqual(versionProblems({ files, record, ...withBaseline() }), [])
})

// @obligation UE-01
// @obligation AC-1
void test('UE-01: with the launch record present and pre-launch mode on, the guard fails', () => {
  assert.deepEqual(launchProblems(launchTag()), [])
  assert.deepEqual(launchProblems(true, true), [
    'contract-v1.0.0 exists, so Baori has launched, but PRE_LAUNCH is still on. Turn it off.',
  ])
  assert.deepEqual(launchProblems(true, false), [])
  assert.deepEqual(launchProblems(false, true), [])
  assert.equal(PRE_LAUNCH_VERSION, '1.0.0')
})

// @obligation UE-01
// @obligation AC-1
void test('UE-01: before launch any version other than 1.0.0 fails, even with its row and hash recorded', () => {
  for (const version of ['1.1.0', '0.9.0', '2.0.0']) {
    const bumped = withPlan(planText, version)
    const text = bumped['plan.json'] ?? ''
    assert.deepEqual(
      versionProblems({ files: bumped, record: rowFor(text, version), baseline: record }),
      [`plan.json carries ${version}, but before launch every schema stays at 1.0.0.`],
    )
  }
})

// @obligation UE-01
// @obligation AC-1
void test('UE-01: before launch an unrecorded byte change fails, a recorded one passes, and nothing went back', () => {
  const changed = planText.replace('"title": "Baori plan"', '"title": "Baori plan, changed"')
  assert.deepEqual(versionProblems({ files: { ...files, 'plan.json': changed }, record }), [
    'plan.json changed, but schema-versions.json records its old sha256. Record the new sha256.',
  ])
  assert.deepEqual(
    versionProblems({
      files: { ...files, 'plan.json': changed },
      record: rowFor(changed, '1.0.0'),
      baseline: record,
    }),
    [],
  )
  const higher: VersionRecords = {
    ...record,
    'plan.json': { version: '1.2.0', sha256: 'old', mark: 'published' },
  }
  assert.deepEqual(versionProblems({ files, record, baseline: higher }), [])
  const removed = Object.fromEntries(Object.entries(record).filter(([n]) => n !== 'plan.json'))
  const withoutFile = { ...files }
  delete withoutFile['plan.json']
  assert.deepEqual(versionProblems({ files: withoutFile, record: removed, baseline: record }), [])
})

// @obligation UE-01
void test('UE-01: a schema with no annotation, no row or a missing file is named', () => {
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
void test('AC-2 I1-b: changed bytes need a recorded sha256, and the sentence says to record it', () => {
  const name = 'protocol/sync-call.json'
  const changed = { ...files, [name]: `${files[name] ?? ''} ` }
  const problems = versionProblems({ files: changed, record })
  assert.equal(problems.length, 1)
  assert.match(problems[0] ?? '', /^protocol\/sync-call\.json changed/)
  assert.match(problems[0] ?? '', /Record the new sha256/)
  const launched = versionProblems({ files: changed, record, preLaunch: false })
  assert.match(launched[0] ?? '', /changed without a version bump.*Raise its version/)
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

// @obligation UE-05
// @obligation AC-5
void test('UE-05 AC-5: the README lists the published set, connector and the road included', () => {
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
  for (const name of ['egret-statement', 'key-rotation', 'trusted-root']) {
    assert.ok(list.includes(`\`${name}\``), `the README names protocol/${name}`)
  }
  for (const name of Object.keys(record).filter((n) => record[n]?.mark === 'internal')) {
    assert.ok(!list.includes(`\`${name.replace(/\.json$/, '')}\``), `${name} is not listed`)
  }
  assert.ok(!list.includes('`calls-list`'), 'calls-list left C9')
  const connector = record['connector.json']
  assert.equal(connector?.mark, 'published')
  assert.equal(connector.sha256, sha256Of(files['connector.json'] ?? ''))
  assert.match(section, /The 24-month promise starts at launch/)
  assert.match(section, /`contract-v1\.0\.0-rc\.N`/)
  assert.ok(section.includes('`https://baori.ai/schema/<name>/v<major>.json`'), 'the id layout')
})

const schemaFilesOnDisk = (dir = 'schema'): string[] =>
  readdirSync(new URL(`../${dir}`, import.meta.url), { withFileTypes: true }).flatMap((entry) =>
    entry.isDirectory()
      ? schemaFilesOnDisk(`${dir}/${entry.name}`)
      : entry.name.endsWith('.json')
        ? [`${dir}/${entry.name}`.slice('schema/'.length)]
        : [],
  )

// @obligation AC-10
void test('AC-10: every schema file under schema/ has exactly one row and every schema row a file; the published set is the pinned one', () => {
  const rows = Object.keys(record).filter((name) => !name.startsWith('crypto/'))
  assert.deepEqual(schemaFilesOnDisk().sort(), rows.sort())
  assert.equal(new Set(Object.keys(record)).size, Object.keys(record).length)
  assert.deepEqual(Object.keys(record).sort(), [...versionedSchemas].sort())
  const published = Object.keys(record).filter((name) => record[name]?.mark === 'published')
  assert.deepEqual(published.sort(), publishedSet)
  assert.deepEqual(versionProblems({ files, record, ...withBaseline() }), [])
})

// @obligation AC-11
void test('AC-11: case, receipt, brain, picture, usage, state and the eight screen schemas stay internal; connector stays published', () => {
  const internal = ['case', 'receipt', 'brain', 'picture', 'usage', 'state']
  const screens = [
    'approvers',
    'connections',
    'controls',
    'models',
    'pinned',
    'recorded',
    'tools',
    'verified',
  ]
  for (const name of [...internal, ...screens]) {
    assert.equal(record[`${name}.json`]?.mark, 'internal', name)
  }
  assert.equal(record['connector.json']?.mark, 'published')
})

// @obligation AC-11
void test('AC-11: the README cites the ruling for the internal set and pins the Egret commit the audit batch was copied from', () => {
  const readme = read('README.md')
  const section = readme.slice(readme.indexOf('## Versions and the published set'))
  assert.match(section, /25 November 2026, question 4/)
  assert.match(section, /AF-D128/)
  assert.match(section, /AF-D121/)
  assert.match(section, /egret\.audit\.batch\.v1/)
  assert.match(section, /egret@d33f3503/)
})

/** The schemas the run watch and the gate operations change, each with a type it gives and whether Go keeps a copy. */
const steps: Readonly<Record<string, { type: string; goCopy: boolean }>> = {
  'slice-policy.json': { type: 'SlicePolicy', goCopy: true },
  'events.json': { type: 'ParkReason', goCopy: false },
}

// @obligation AC-54
void test('AC-54: each schema of the run watch and the gate has its hash, types, reader and Go copy in step', () => {
  const types = read('src/types.ts')
  for (const [name, { type, goCopy }] of Object.entries(steps)) {
    assert.equal(record[name]?.sha256, sha256Of(files[name] ?? ''), name)
    assert.match(types, new RegExp(`export (type|interface) ${type}\\b`), name)
    if (!goCopy) continue
    const copies = '../../runtime/internal/contract/schemas'
    assert.equal(read(`${copies}/writer/${name}`), files[name], `the Go copy of ${name}`)
    assert.equal(
      read(`${copies}/reader/${name}`),
      read(`reader/${name}`),
      `the Go reader of ${name}`,
    )
  }
  assert.deepEqual(versionProblems({ files, record, ...withBaseline() }), [])
})
