import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

import { readRecord } from '../packages/baori/src/cli/deploy/release/release-history.js'
import type {
  Release,
  ReleaseRecord,
} from '../packages/baori/src/cli/deploy/release/release-record.js'
import { main } from '../packages/baori/src/cli/main.js'
import {
  cloudFlags,
  cloudKit,
  hexDigest,
  planted,
  printed,
  repositories,
  type CloudKit,
} from './deploy-clouds/kit.js'

const clouds = ['azure', 'gcp', 'digitalocean'] as const
const at = (kit: CloudKit) => ({ root: kit.p.root, target: kit.target, environment: 'production' })
const flagOf = (args: readonly string[], name: string): string | undefined =>
  args.includes(name) ? args[args.indexOf(name) + 1] : undefined
const last = (kit: CloudKit): readonly string[] => kit.go.at(-1) ?? []
const withoutInstall = (kit: CloudKit): string[] =>
  kit.events.filter((one) => ['print-pin', 'build', 'push', 'sign', 'deploy'].includes(one))

async function deployedTwice(kit: CloudKit): Promise<void> {
  assert.equal(await kit.deploy(), 0, printed(kit))
  const upgraded = kit.answers
  upgraded.runtime = 11
  assert.equal(await kit.deploy(), 0, printed(kit))
  kit.events.splice(0)
  kit.go.splice(0)
}

/** The newest release of a record, which a deploy must have put first. */
function newest(record: ReleaseRecord): Release {
  const release = record.releases.at(0)
  assert.ok(release !== undefined, 'the record keeps no release')
  return release
}

/** The kept record of the kit's target, which a deploy must have written. */
function keptOf(kit: CloudKit): ReleaseRecord {
  const record = readRecord(at(kit))
  assert.ok(record !== undefined, 'no release record was written')
  return record
}

// @obligation SV-97
// @obligation AC-59
void test('AC-59: baori deploy --target azure, gcp and digitalocean each run print-pin, build, push, sign and deploy with the cloud flags', async () => {
  for (const cloud of clouds) {
    const kit = cloudKit(cloud)
    try {
      assert.equal(await kit.deploy(), 0, printed(kit))
      assert.deepEqual(kit.events, ['print-pin', 'build', 'push', 'sign', 'deploy'])
      const args = last(kit)
      assert.equal(flagOf(args, '--target'), cloud)
      assert.equal(flagOf(args, '--region'), flagOf(cloudFlags[cloud] ?? [], '--region'))
      assert.equal(flagOf(args, '--account'), flagOf(cloudFlags[cloud] ?? [], '--account'))
      assert.equal(flagOf(args, '--credentials'), 'env:SANDBOX_')
      assert.equal(flagOf(args, '--image-key'), join(kit.p.root, 'cosign.pub'))
      assert.ok(!args.includes('--state'))
      assert.match(flagOf(args, '--image') ?? '', new RegExp(`^${repositories[cloud] ?? ''}@`, 'u'))
    } finally {
      kit.p.drop()
    }
  }
})

// @obligation SV-97
// @obligation AC-59
void test('AC-59: another target flag, or a cloud flag left out, is refused before anything runs', async () => {
  const refusals: readonly (readonly [string, readonly string[], RegExp])[] = [
    ['azure', ['--state', 'state.json'], /--target azure does not read --state/u],
    ['digitalocean', ['--state', 'state.json'], /--target digitalocean does not read --state/u],
    ['gcp', ['--rollback-digest', hexDigest(1)], /Unknown option '--rollback-digest'/u],
    ['azure', ['--credentials', 'AZURE_CLIENT_SECRET'], /env or env:<PREFIX>, never a value/u],
  ]
  for (const [cloud, more, said] of refusals) {
    const kit = cloudKit(cloud)
    try {
      assert.equal(await kit.deploy(...more), 1)
      assert.match(printed(kit), said)
      assert.deepEqual(kit.go, [])
      assert.deepEqual(kit.events, [])
    } finally {
      kit.p.drop()
    }
  }
})

// @obligation SV-97
// @obligation AC-59
void test('AC-59: gcp without --account and azure without --region are refused naming the flag, before anything runs', async () => {
  for (const [cloud, flag] of [
    ['gcp', '--account'],
    ['azure', '--region'],
  ] as const) {
    const kit = cloudKit(cloud)
    try {
      const without = (cloudFlags[cloud] ?? []).filter(
        (one, i, all) => one !== flag && all[i - 1] !== flag,
      )
      const code = await main(
        [
          'deploy',
          '--target',
          cloud,
          ...without,
          '--sign-key',
          kit.keyPath,
          '--to',
          'http://127.0.0.1:1',
        ],
        kit.p.io,
        kit.seams,
      )
      assert.equal(code, 1)
      assert.match(
        printed(kit),
        new RegExp(`--target ${cloud} needs ${flag}, and none was given`, 'u'),
      )
      assert.deepEqual(kit.go, [])
    } finally {
      kit.p.drop()
    }
  }
})

// @obligation SV-97
// @obligation AC-59
void test('AC-59: a cloud credential under the prefix is never printed when the Go deploy echoes it', async () => {
  const kit = cloudKit('digitalocean')
  try {
    kit.answers.refusal = `token ${planted} refused`
    assert.equal(await kit.deploy(), 1)
    assert.ok(!printed(kit).includes(planted))
    assert.match(printed(kit), /\[hidden\]/u)
  } finally {
    kit.p.drop()
  }
})

// @obligation AC-26
void test('AC-26: every agent image deploy, aws and each cloud, records its signed payload, signature, digest, runtime and pin bundle', async () => {
  for (const target of ['aws', ...clouds]) {
    const kit = cloudKit(target)
    try {
      assert.equal(await kit.deploy(), 0, printed(kit))
      const record = keptOf(kit)
      const release = newest(record)
      const repository = repositories[target] ?? ''
      assert.equal(record.live, hexDigest(1))
      assert.deepEqual(
        [release.image, release.runtimeDigest, release.signature, release.pinBundle.image],
        [
          `${repository}@${hexDigest(1)}`,
          hexDigest(10),
          'ZmFrZS1zaWduYXR1cmU=',
          `${repository}@${hexDigest(10)}`,
        ],
      )
      assert.equal(Buffer.from(release.payload, 'base64').toString('utf8'), kit.payloads[0])
    } finally {
      kit.p.drop()
    }
  }
})

// @obligation AC-26
void test('AC-26: the record keeps the newest ten releases', async () => {
  const kit = cloudKit('gcp')
  try {
    for (let n = 0; n < 11; n += 1) assert.equal(await kit.deploy(), 0, printed(kit))
    const digests = keptOf(kit).releases.map((one) => one.digest)
    assert.equal(digests.length, 10)
    assert.deepEqual([digests[0], digests[9]], [hexDigest(11), hexDigest(2)])
  } finally {
    kit.p.drop()
  }
})

// @obligation AC-26
void test('AC-26: the migration the pin names is bound into the signed payload and kept in the record', async () => {
  const kit = cloudKit('azure', { runtime: 10, schema: { level: 3, breaking: true } })
  try {
    assert.equal(await kit.deploy(), 0, printed(kit))
    const optional = (JSON.parse(kit.payloads[0] ?? '{}') as { optional: Record<string, string> })
      .optional
    assert.equal(optional['baori.migration-level'], '3')
    assert.equal(optional['baori.migration-breaking'], 'true')
    assert.deepEqual(newest(keptOf(kit)).migration, { level: 3, breaking: true })
  } finally {
    kit.p.drop()
  }
})

// @obligation SV-99
// @obligation AC-62
// @obligation AC-27
void test('AC-62: baori rollback --target redeploys the kept image across a runtime upgrade with no build, push or sign', async () => {
  for (const cloud of clouds) {
    const kit = cloudKit(cloud)
    try {
      await deployedTwice(kit)
      assert.equal(await kit.rollback(), 0, printed(kit))
      assert.deepEqual(withoutInstall(kit), [])
      assert.deepEqual(kit.events, ['rollback'])
      const args = last(kit)
      assert.equal(flagOf(args, '--rollback-digest'), hexDigest(1))
      assert.equal(flagOf(args, '--image-key'), join(kit.p.root, 'cosign.pub'))
      assert.equal(flagOf(args, '--root'), kit.p.root)
      assert.equal(flagOf(args, '--region'), flagOf(cloudFlags[cloud] ?? [], '--region'))
      assert.ok(!args.includes('--first-policy-digest'))
      const record = keptOf(kit)
      assert.equal(record.live, hexDigest(1))
      const runtimes = record.releases.map((one) => one.runtimeDigest)
      assert.deepEqual(runtimes, [hexDigest(11), hexDigest(10)])
      assert.match(printed(kit), new RegExp(`deployed ${hexDigest(1)} on ${cloud}`, 'u'))
    } finally {
      kit.p.drop()
    }
  }
})

// @obligation SV-99
// @obligation AC-62
void test('AC-62: the rollback key is the customer key file beside --sign-key, never the public key the record holds', async () => {
  const kit = cloudKit('gcp')
  try {
    await deployedTwice(kit)
    assert.equal(await kit.rollback(), 0, printed(kit))
    const key = flagOf(last(kit), '--image-key') ?? ''
    assert.equal(key, join(kit.p.root, 'cosign.pub'))
    assert.ok(!last(kit).some((arg) => arg.includes('fake-customer-public-key')))
    assert.equal(readFileSync(key, 'utf8'), 'fake-customer-public-key\n')
  } finally {
    kit.p.drop()
  }
})

// @obligation AC-27
// @obligation SV-99
void test('AC-27: two rollbacks in a row and a rerun after an interrupted one all end on the same release', async () => {
  const kit = cloudKit('digitalocean')
  try {
    await deployedTwice(kit)
    kit.answers.rollbackFails = true
    assert.equal(await kit.rollback(), 1)
    assert.equal(readRecord(at(kit))?.live, hexDigest(2))
    kit.answers.rollbackFails = false
    assert.equal(await kit.rollback(), 0, printed(kit))
    assert.equal(await kit.rollback(), 0, printed(kit))
    const digests = kit.go.map((args) => flagOf(args, '--rollback-digest'))
    assert.deepEqual(digests, [hexDigest(1), hexDigest(1), hexDigest(1)])
    assert.equal(readRecord(at(kit))?.live, hexDigest(1))
  } finally {
    kit.p.drop()
  }
})

// @obligation AC-27
// @obligation SV-99
void test('AC-27: a named --digest goes to that kept release', async () => {
  const kit = cloudKit('azure')
  try {
    await deployedTwice(kit)
    assert.equal(await kit.deploy(), 0, printed(kit))
    kit.go.length = 0
    assert.equal(await kit.rollback('--digest', hexDigest(1)), 0, printed(kit))
    assert.equal(flagOf(last(kit), '--rollback-digest'), hexDigest(1))
  } finally {
    kit.p.drop()
  }
})

// @obligation SV-99
// @obligation AC-62
void test('AC-62: baori rollback --target with nothing kept, with --estimate, or on the server is refused before the Go deploy runs', async () => {
  const kit = cloudKit('gcp')
  try {
    assert.equal(await kit.rollback(), 1)
    assert.match(printed(kit), /no kept releases.*Run baori deploy/u)
    assert.equal(await kit.rollback('--estimate'), 1)
    assert.match(printed(kit), /Unknown option '--estimate'/u)
    assert.deepEqual(kit.go, [])
  } finally {
    kit.p.drop()
  }
  const server = cloudKit('server')
  try {
    const code = await main(['rollback', '--target', 'server'], server.p.io, server.seams)
    assert.equal(code, 1)
    assert.match(printed(server), /baori rollback --target takes aws, azure, gcp or digitalocean/u)
    assert.deepEqual(server.go, [])
  } finally {
    server.p.drop()
  }
})
