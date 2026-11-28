import assert from 'node:assert/strict'
import { existsSync, readFileSync, writeFileSync } from 'node:fs'
import { test } from 'node:test'

import {
  readRecord,
  recordDeploy,
  recordPath,
  type RecordAt,
} from '../src/cli/deploy/release/release-history.js'
import { keptReleases, recordVersion } from '../src/cli/deploy/release/release-record.js'
import { digestOf, folder, releaseOf } from './ship/release-support.js'

// @obligation AC-26
// @obligation AC-28

const where = (root: string): RecordAt => ({ root, target: 'aws', environment: 'production' })

void test('AC-26: a deploy writes .baori/releases/<target>-<environment>.json with its payload, signature, digest, runtime digest and pin bundle', () => {
  const f = folder()
  try {
    const at = where(f.root)
    recordDeploy({ ...at, release: releaseOf(0) })
    assert.ok(recordPath(at).endsWith('.baori/releases/aws-production.json'))
    const file = JSON.parse(readFileSync(recordPath(at), 'utf8')) as Record<string, unknown>
    assert.equal(file.version, recordVersion)
    assert.equal(file.live, digestOf(0))
    const kept = (file.releases as Record<string, unknown>[])[0] ?? {}
    for (const key of ['image', 'digest', 'runtimeDigest', 'payload', 'signature', 'pinBundle'])
      assert.ok(kept[key] !== undefined, `${key} is recorded`)
    assert.ok(!existsSync(`${recordPath(at)}.partial`))
  } finally {
    f.drop()
  }
})

void test('AC-26: the record keeps the newest ten releases, newest first', () => {
  const f = folder()
  try {
    const at = where(f.root)
    for (let n = 0; n < 12; n += 1) recordDeploy({ ...at, release: releaseOf(n) })
    const digests = (readRecord(at)?.releases ?? []).map((one) => one.digest)
    assert.equal(digests.length, keptReleases)
    assert.equal(digests[0], digestOf(11))
    assert.equal(digests.at(-1), digestOf(2))
  } finally {
    f.drop()
  }
})

void test('AC-26: a deploy of a digest already kept moves it to the front and keeps one copy', () => {
  const f = folder()
  try {
    const at = where(f.root)
    for (const n of [0, 1, 0]) recordDeploy({ ...at, release: releaseOf(n) })
    const record = readRecord(at)
    assert.deepEqual(
      record?.releases.map((one) => one.digest),
      [digestOf(0), digestOf(1)],
    )
    assert.equal(readRecord(at)?.rollbackTo, digestOf(1))
  } finally {
    f.drop()
  }
})

void test('AC-26: the default rollback target is the digest that was live before the last deploy', () => {
  const f = folder()
  try {
    const at = where(f.root)
    assert.equal(recordDeploy({ ...at, release: releaseOf(0) }).rollbackTo, null)
    assert.equal(recordDeploy({ ...at, release: releaseOf(1) }).rollbackTo, digestOf(0))
  } finally {
    f.drop()
  }
})

void test('AC-26: a deploy replaces a record that cannot be read instead of extending it', () => {
  const f = folder()
  try {
    const at = where(f.root)
    recordDeploy({ ...at, release: releaseOf(0) })
    writeFileSync(recordPath(at), 'not json')
    recordDeploy({ ...at, release: releaseOf(1) })
    assert.equal(readRecord(at)?.releases.length, 1)
  } finally {
    f.drop()
  }
})

void test('AC-26: an environment name that is a path is refused before any file is touched', () => {
  const f = folder()
  try {
    assert.throws(
      () => recordPath({ root: f.root, target: 'aws', environment: '../escape' }),
      /cannot be used in a file name/u,
    )
  } finally {
    f.drop()
  }
})

void test('AC-28: a record with no file reads as nothing kept', () => {
  const f = folder()
  try {
    assert.equal(readRecord(where(f.root)), undefined)
  } finally {
    f.drop()
  }
})

const tampers: [string, (record: Record<string, unknown>) => void, RegExp][] = [
  ['another version', (r) => void Object.assign(r, { version: 2 }), /version 2/u],
  [
    'a payload that binds another runtime',
    (r) => {
      const one = (r.releases as Record<string, string>[])[0]
      if (one !== undefined) one.runtimeDigest = `sha256:${'9'.repeat(64)}`
    },
    /does not bind the runtime digest/u,
  ],
  [
    'an image that is not its digest',
    (r) => {
      const one = (r.releases as Record<string, string>[])[0]
      if (one !== undefined) one.digest = `sha256:${'9'.repeat(64)}`
    },
    /by digest/u,
  ],
  [
    'a missing pin bundle',
    (r) => {
      Object.assign((r.releases as Record<string, unknown>[])[0] ?? {}, { pinBundle: undefined })
    },
    /pin bundle/u,
  ],
  [
    'another environment',
    (r) => void Object.assign(r, { environment: 'staging' }),
    /another target or environment/u,
  ],
]

for (const [name, change, said] of tampers)
  void test(`AC-28: a record with ${name} is refused as untrusted and names a normal deploy`, () => {
    const f = folder()
    try {
      const at = where(f.root)
      recordDeploy({ ...at, release: releaseOf(0) })
      const record = JSON.parse(readFileSync(recordPath(at), 'utf8')) as Record<string, unknown>
      change(record)
      writeFileSync(recordPath(at), JSON.stringify(record))
      assert.throws(
        () => readRecord(at),
        (error: Error) => said.test(error.message) && error.message.includes('baori deploy again'),
      )
    } finally {
      f.drop()
    }
  })
