import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { test } from 'node:test'

import {
  schemaVersions,
  sha256Of,
  versionedPath,
  versionedSchemas,
  versionProblems,
} from '../src/index.js'

const read = (path: string): string => readFileSync(new URL(`../${path}`, import.meta.url), 'utf8')
const files = Object.fromEntries(versionedSchemas.map((name) => [name, read(versionedPath(name))]))

/** The schemas the run watch and the gate operations change, each with the type it gives, if any, and whether Go keeps a copy. */
const steps: Readonly<Record<string, { type?: string; goCopy: boolean }>> = {
  'pinned-runs.json': { type: 'PinnedRuns', goCopy: true },
  'common.json': { goCopy: true },
  'gate-upload.json': { type: 'GateUploadRequest', goCopy: true },
  'gate-request.json': { type: 'GateRequest', goCopy: true },
  'protocol/desired-state.json': { goCopy: false },
  'desired-upload.json': { type: 'DesiredUploadRequest', goCopy: true },
  'location-upload.json': { type: 'LocationUploadRequest', goCopy: true },
  'slice-policy.json': { type: 'SlicePolicy', goCopy: true },
  'events.json': { type: 'ParkReason', goCopy: false },
}

// @obligation AC-54
void test('AC-54: each schema of the run watch and the gate has its hash, types, reader and Go copy in step', () => {
  const types = read('src/types.ts')
  for (const [name, { type, goCopy }] of Object.entries(steps)) {
    assert.equal(schemaVersions[name]?.sha256, sha256Of(files[name] ?? ''), name)
    if (type !== undefined)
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
  assert.deepEqual(versionProblems({ files, record: schemaVersions }), [])
})
