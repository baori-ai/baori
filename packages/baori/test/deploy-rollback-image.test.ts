import assert from 'node:assert/strict'
import { readFileSync, writeFileSync } from 'node:fs'
import { test } from 'node:test'

import type { DeploySeams } from '../src/cli/deploy/deploy-command.js'
import { readRecord, recordDeploy, recordPath } from '../src/cli/deploy/release/release-history.js'
import { rollbackImage } from '../src/cli/deploy/release/rollback-image.js'
import { digestOf, folder, releaseOf, runtimeOf } from './ship/release-support.js'

// @obligation AC-27
// @obligation AC-28
// @obligation AC-29

const flags = { target: 'aws', environment: 'production', estimate: false }
const ok = { ok: true, step: 'deploy', code: '', message: '', recover: '', digest: '' }

interface Seen {
  calls: string[][]
  forbidden: string[]
}

function seams(saw: Seen, said: unknown = ok): DeploySeams {
  const refuse = (name: string) => () => {
    saw.forbidden.push(name)
    throw new Error(`${name} must not run on a rollback`)
  }
  return {
    buildImage: refuse('build'),
    signImage: refuse('sign'),
    runDeploy: (args) => {
      saw.calls.push([...args])
      return Promise.resolve({ code: 0, stdout: JSON.stringify(said), stderr: '' })
    },
  }
}

const flagOf = (call: string[], flag: string): string | undefined =>
  call.includes(flag) ? call[call.indexOf(flag) + 1] : undefined
const imageOf = (call: string[]): string | undefined => flagOf(call, '--rollback-digest')
const fresh = (): Seen => ({ calls: [], forbidden: [] })
const customerKey = '/customer/config/cosign.pub'

function run(root: string, saw: Seen, to?: string) {
  const lines: string[] = []
  const io = { cwd: root, out: (line: string) => void lines.push(line), err: () => undefined }
  return {
    lines,
    done: rollbackImage({
      flags,
      io,
      seams: seams(saw),
      argsOf: () => ['--target', 'aws', '--environment', 'production'],
      to,
      keyFile: customerKey,
    }),
  }
}

function kept(root: string, count: number, extra: Parameters<typeof releaseOf>[1] = {}): void {
  for (let n = 0; n < count; n += 1)
    recordDeploy({
      root,
      target: 'aws',
      environment: 'production',
      release: releaseOf(n, n === 0 ? extra : {}),
    })
}

const at = (root: string) => ({ root, target: 'aws', environment: 'production' })

void test('AC-27: rollback gives the Go deploy the previous release with no build, push or sign step', async () => {
  const f = folder()
  try {
    kept(f.root, 2)
    const saw = fresh()
    await run(f.root, saw).done
    assert.deepEqual(saw.forbidden, [])
    const call = saw.calls[0] ?? []
    assert.ok(call.includes('--rollback-kept'))
    assert.equal(imageOf(call), digestOf(0))
    assert.equal(flagOf(call, '--root'), f.root)
    for (const flag of ['--push', '--print-pin', '--image', '--image-payload', '--image-signature'])
      assert.ok(!call.includes(flag))
  } finally {
    f.drop()
  }
})

void test('AC-27: rollback to a named digest goes to that release', async () => {
  const f = folder()
  try {
    kept(f.root, 3)
    const saw = fresh()
    await run(f.root, saw, digestOf(0)).done
    assert.equal(imageOf(saw.calls[0] ?? []), digestOf(0))
  } finally {
    f.drop()
  }
})

void test('AC-27: a named digest that is not kept is refused before any cloud call, listing the kept ones', async () => {
  const f = folder()
  try {
    kept(f.root, 2)
    const saw = fresh()
    await assert.rejects(run(f.root, saw, digestOf(9)).done, /not a kept release.*Name one of/u)
    assert.equal(saw.calls.length, 0)
  } finally {
    f.drop()
  }
})

void test('AC-27: a rerun after an interrupted rollback ends on the same image', async () => {
  const f = folder()
  try {
    kept(f.root, 3)
    const saw = fresh()
    const broken = { ...seams(saw), runDeploy: () => Promise.reject(new Error('interrupted')) }
    await assert.rejects(
      rollbackImage({
        flags,
        io: { cwd: f.root, out: () => undefined, err: () => undefined },
        seams: broken,
        argsOf: () => [],
        keyFile: customerKey,
      }),
      /interrupted/u,
    )
    assert.equal(readRecord(at(f.root))?.live, digestOf(2))
    await run(f.root, saw).done
    assert.equal(readRecord(at(f.root))?.live, digestOf(1))
  } finally {
    f.drop()
  }
})

void test('AC-27: two rollbacks in a row go to the same release, not two back', async () => {
  const f = folder()
  try {
    kept(f.root, 3)
    const saw = fresh()
    await run(f.root, saw).done
    await run(f.root, saw).done
    const images = saw.calls.map(imageOf)
    assert.deepEqual(images, [digestOf(1), digestOf(1)])
  } finally {
    f.drop()
  }
})

void test('AC-27: rollback gives Go the customer key from the deploy command, never the record copy', async () => {
  const f = folder()
  try {
    kept(f.root, 2)
    const saw = fresh()
    await run(f.root, saw).done
    const call = saw.calls[0] ?? []
    assert.equal(flagOf(call, '--image-key'), customerKey)
    assert.ok(!call.some((arg) => arg.includes('fake-public-key')))
  } finally {
    f.drop()
  }
})

void test('AC-28: nothing kept is refused naming a normal deploy as the recovery', async () => {
  const f = folder()
  try {
    const saw = fresh()
    await assert.rejects(run(f.root, saw).done, /no kept releases.*Run baori deploy/u)
    kept(f.root, 1)
    await assert.rejects(run(f.root, saw).done, /no earlier release is kept.*Run baori deploy/u)
    assert.equal(saw.calls.length, 0)
  } finally {
    f.drop()
  }
})

void test('AC-28: a tampered record is refused before any cloud call', async () => {
  const f = folder()
  try {
    kept(f.root, 2)
    const record = readFileSync(recordPath(at(f.root)), 'utf8').replace(runtimeOf(1), runtimeOf(7))
    writeFileSync(recordPath(at(f.root)), record)
    const saw = fresh()
    await assert.rejects(run(f.root, saw).done, /release-record-untrusted/u)
    assert.equal(saw.calls.length, 0)
  } finally {
    f.drop()
  }
})

void test('AC-29: a release whose runtime predates a non-additive migration is refused with a named reason', async () => {
  const f = folder()
  try {
    kept(f.root, 1, { migration: { level: 3, breaking: false } })
    recordDeploy({
      ...at(f.root),
      release: releaseOf(1, { migration: { level: 4, breaking: true } }),
    })
    recordDeploy({
      ...at(f.root),
      release: releaseOf(2, { migration: { level: 4, breaking: false } }),
    })
    const saw = fresh()
    await assert.rejects(
      run(f.root, saw, digestOf(0)).done,
      /non-additive run database migration.*never restores data/u,
    )
    assert.equal(saw.calls.length, 0)
  } finally {
    f.drop()
  }
})

void test('AC-29: a release at or after the non-additive migration is allowed', async () => {
  const f = folder()
  try {
    kept(f.root, 1, { migration: { level: 3, breaking: false } })
    recordDeploy({
      ...at(f.root),
      release: releaseOf(1, { migration: { level: 4, breaking: true } }),
    })
    recordDeploy({
      ...at(f.root),
      release: releaseOf(2, { migration: { level: 4, breaking: false } }),
    })
    const saw = fresh()
    await run(f.root, saw, digestOf(1)).done
    assert.equal(saw.calls.length, 1)
  } finally {
    f.drop()
  }
})
