import assert from 'node:assert/strict'
import { existsSync, readdirSync, readFileSync } from 'node:fs'
import { test } from 'node:test'

import * as crypto from '../src/crypto/index.js'
import {
  algorithmsOf,
  CryptoRefusal,
  compareVersions,
  endDateCheck,
  endDateProblems,
  loadCryptoSuite,
  parseCryptoSuite,
  suiteProblems,
} from '../src/crypto/suite.js'
import type { CryptoSuite } from '../src/crypto/types.js'
import {
  checkMemoryCall,
  dataSchemaOf,
  sha256Of,
  versionedPath,
  versionedSchemas,
  versionProblems,
  type VersionRecords,
} from '../src/index.js'
import { newAjv } from '../src/validate.js'

const repo = new URL('../../../', import.meta.url)
const text = (path: string): string => readFileSync(new URL(`../${path}`, import.meta.url), 'utf8')
const json = (path: string): unknown => JSON.parse(text(path))
const shipped = (): CryptoSuite => json('crypto/crypto-suite.json') as CryptoSuite
const TODAY = '2026-12-08'

const expectedSuite: CryptoSuite = {
  suite: '2026.12',
  floor: '2026.12',
  transit: { keyExchange: 'x25519-mlkem768', minTls: '1.3' },
  signing: { longLived: 'ecdsa-p256-sha256+ml-dsa-65', request: 'ecdsa-p256-sha256' },
  sealing: { cipher: 'aes-256-gcm' },
  mac: 'hmac-sha256',
  keyedDigest: 'hmac-sha256',
  kdf: 'hkdf-sha256',
  digest: 'sha256',
  spare: null,
  stillAccepted: [{ job: 'sealing', algorithm: 'aes-256-gcm-untagged', endDate: '2027-06-30' }],
  rotation: { serverKey: '90d', memoryKey: '365d' },
}

interface Scheme {
  name: string
  algorithm: string
  kind: string
  reason: string
  files: string[]
}

const schemaCheck = (name: string): ((value: unknown) => boolean) => {
  const check = newAjv().compile(json(`crypto/${name}.schema.json`) as object)
  return (value) => check(value)
}

// @obligation AC-1
void test('AC-1: crypto-suite.json holds exactly the FR-1 values, with the one C2 stillAccepted entry', () => {
  assert.deepEqual(shipped(), expectedSuite)
  assert.equal(schemaCheck('crypto-suite')(shipped()), true)
})

// @obligation AC-1
void test('AC-1: vendor-schemes.json keeps the 11 #105 vendor entries and the C1 protocol entries, each with a reason and real files', () => {
  const schemes = json('crypto/vendor-schemes.json') as Scheme[]
  assert.equal(schemaCheck('vendor-schemes')(schemes), true)
  const of = (kind: string): string[] => schemes.filter((s) => s.kind === kind).map((s) => s.name)
  const vendors = 'stripe slack hubspot-v3 github twilio teams ed25519 hmac-sha256 s3-content-md5'
  assert.equal(of('vendor').join(' '), `${vendors} pusher-body-md5 websocket-sha1`)
  const protocols = 'oidc-jwks aws-sigv4 google-rs256 webauthn-es256 local-ca customer-held-keys'
  assert.equal(
    of('protocol').join(' '),
    `${protocols} sigstore-trusted-root aws-teardown-delete-memory-key`,
  )
  const byName = new Map(schemes.map((s) => [s.name, s]))
  assert.deepEqual(byName.get('s3-content-md5')?.files, ['runtime/internal/drivers/aws/s3/s3.go'])
  const teardown = byName.get('aws-teardown-delete-memory-key')?.files ?? []
  assert.ok(teardown.includes('runtime/internal/drivers/aws/secrets/secrets.go'))
  for (const scheme of schemes) {
    assert.ok(scheme.reason.length > 10, scheme.name)
    for (const file of scheme.files)
      assert.ok(existsSync(new URL(file, repo)), `${scheme.name}: ${file}`)
  }
})

// @obligation AC-2
void test('AC-2: the schema and the loader refuse a missing job, an unknown algorithm and a stillAccepted entry without endDate; the loader refuses a floor above the suite', () => {
  const check = schemaCheck('crypto-suite')
  const cases = readdirSync(new URL('../conformance/crypto-suite/fail/', import.meta.url)).sort()
  assert.equal(cases.length, 4)
  for (const file of cases) {
    const value = json(`conformance/crypto-suite/fail/${file}`) as CryptoSuite
    assert.notDeepEqual(suiteProblems(value, TODAY), [], file)
    assert.equal(check(value), file === 'floor-above-suite.json', file)
  }
  const sentences = (change: Partial<CryptoSuite>): string[] =>
    suiteProblems({ ...shipped(), ...change }, TODAY)
  assert.deepEqual(sentences({ kdf: '' }), [
    'The crypto suite is missing the kdf job; name its algorithm.',
  ])
  assert.deepEqual(sentences({ mac: 'hmac-md5' }), [
    'The crypto suite names hmac-md5 for mac, which has no driver; name a registered algorithm.',
  ])
  assert.deepEqual(sentences({ floor: '2027.1' }), [
    'The crypto suite floor 2027.1 is above its version 2026.12; lower the floor.',
  ])
})

// @obligation AC-2
void test('AC-2: the loader names swap-drill for release builds, and checks every part of the suite', () => {
  const variant = { ...shipped(), sealing: { cipher: 'swap-drill' } }
  assert.deepEqual(suiteProblems(variant, TODAY), [
    'The crypto suite names swap-drill for sealing, but release builds carry no swap-drill driver; use the shipped suite.',
  ])
  assert.deepEqual(
    suiteProblems(variant, TODAY, () => true),
    [],
  )
  const broken = { ...shipped(), transit: null } as unknown as CryptoSuite
  assert.match(
    suiteProblems(broken, TODAY)[0] ?? '',
    /missing transit, signing, sealing or rotation/u,
  )
  const odd: CryptoSuite = {
    ...shipped(),
    suite: '2026.13',
    transit: { keyExchange: 'x25519-mlkem768', minTls: '1.2' },
    rotation: { serverKey: '90 days', memoryKey: '365d' },
    spare: 'slh-dsa',
    stillAccepted: 'none' as unknown as CryptoSuite['stillAccepted'],
  }
  assert.deepEqual(suiteProblems(odd, TODAY), [
    'The crypto suite names slh-dsa for signing.longLived, which has no driver; name a registered algorithm.',
    'The crypto suite and floor versions must be YYYY.MM, such as 2026.12.',
    'The crypto suite minTls must be 1.3.',
    'The crypto suite rotation periods must be days, such as 90d.',
    'A stillAccepted entry needs a job, an algorithm and an endDate (YYYY-MM-DD); add them.',
  ])
  assert.deepEqual(suiteProblems({ ...shipped(), spare: 'ml-dsa-65' }, TODAY), [])
  assert.throws(() => parseCryptoSuite(JSON.stringify(variant), TODAY), CryptoRefusal)
})

// @obligation AC-3
void test('AC-3: the end-date check fails the day after a stillAccepted endDate and passes on the endDate itself', () => {
  assert.deepEqual(endDateProblems(shipped(), '2027-06-30'), [])
  assert.deepEqual(endDateProblems(shipped(), '2027-07-01'), [
    'aes-256-gcm-untagged for sealing was accepted only until 2027-06-30; remove it from stillAccepted.',
  ])
  assert.deepEqual(endDateProblems({ ...shipped(), stillAccepted: [] }, '2099-01-01'), [])
  const lines: string[] = []
  const report = (line: string): void => {
    lines.push(line)
  }
  assert.equal(endDateCheck('2027-06-30', report), 0)
  assert.deepEqual(lines, [])
  assert.equal(endDateCheck('2027-07-01', report), 1)
  assert.equal(lines.length, 1)
  const scripts = (json('package.json') as { scripts: Record<string, string> }).scripts
  assert.match(scripts['check:crypto-end-dates'] ?? '', /endDateCheck\(process\.env\.BAORI_TODAY/u)
})

// @obligation AC-4
void test('AC-4: the scanner reads packages/contract/crypto, every crypto file has a 1.0.0 row, and the pass and fail cases hold', () => {
  const crypto = versionedSchemas.filter((name) => name.startsWith('crypto/'))
  assert.deepEqual(crypto, [
    'crypto/crypto-report.schema.json',
    'crypto/crypto-suite.json',
    'crypto/crypto-suite.schema.json',
    'crypto/vendor-schemes.json',
    'crypto/vendor-schemes.schema.json',
  ])
  const record = json('schema-versions.json') as VersionRecords
  const files = Object.fromEntries(
    versionedSchemas.map((name) => [name, text(versionedPath(name))]),
  )
  for (const name of crypto) assert.equal(record[name]?.version, '1.0.0', name)
  assert.equal(
    record['crypto/crypto-suite.json']?.sha256,
    sha256Of(text('crypto/crypto-suite.json')),
  )
  assert.deepEqual(versionProblems({ files, record }), [])
  assert.equal(dataSchemaOf('crypto/vendor-schemes.json'), 'crypto/vendor-schemes.schema.json')
  assert.equal(dataSchemaOf('crypto/vendor-schemes.schema.json'), undefined)
  assert.equal(versionedPath('plan.json'), 'schema/plan.json')
  const changed = {
    ...files,
    'crypto/crypto-suite.json': text('crypto/crypto-suite.json').replace('90d', '30d'),
  }
  assert.deepEqual(versionProblems({ files: changed, record }), [
    'crypto/crypto-suite.json changed, but schema-versions.json records its old sha256. Record the new sha256.',
  ])
  const gone = { ...files, 'crypto/vendor-schemes.json': undefined }
  assert.deepEqual(versionProblems({ files: gone, record }), [
    'crypto/vendor-schemes.json is missing',
  ])
  const launched = versionProblems({ files: changed, record, preLaunch: false })
  assert.match(launched[0] ?? '', /^crypto\/crypto-suite\.json changed without a version bump/u)
  for (const [contract, check] of [
    [
      'crypto-suite',
      (v: unknown) =>
        schemaCheck('crypto-suite')(v) && suiteProblems(v as CryptoSuite, TODAY).length === 0,
    ],
    ['vendor-schemes', schemaCheck('vendor-schemes')],
  ] as const) {
    for (const kind of ['pass', 'fail']) {
      const dir = `conformance/${contract}/${kind}/`
      const cases = readdirSync(new URL(`../${dir}`, import.meta.url))
      assert.ok(cases.length > 0, dir)
      for (const file of cases) assert.equal(check(json(dir + file)), kind === 'pass', dir + file)
    }
  }
  assert.deepEqual(json('conformance/crypto-suite/pass/shipped.json'), shipped())
  assert.deepEqual(
    json('conformance/vendor-schemes/pass/shipped.json'),
    json('crypto/vendor-schemes.json'),
  )
})

// @obligation AC-65
void test('AC-65: the Node loader reads the real shipped crypto-suite.json and gives the expected values', () => {
  const loaded = loadCryptoSuite()
  assert.equal(loaded.suite, '2026.12')
  assert.equal(loaded.sealing.cipher, 'aes-256-gcm')
  assert.deepEqual(algorithmsOf(loaded, 'signing.longLived'), ['ecdsa-p256-sha256', 'ml-dsa-65'])
  assert.deepEqual(crypto.cryptoSuite, expectedSuite)
  assert.ok(Object.isFrozen(crypto.cryptoSuite))
  assert.deepEqual(parseCryptoSuite(text('crypto/crypto-suite.json'), TODAY), expectedSuite)
  assert.ok(compareVersions('2027.1', '2026.12') > 0)
  assert.ok(compareVersions('2026.11', '2026.12') < 0)
  assert.equal(crypto.compareVersions('2026.12', '2026.12'), 0)
  assert.throws(() => compareVersions('2026', '2026.12'), RangeError)
})

// @obligation AC-65
void test('AC-65 FR-50: @baori/contract/crypto exports exactly the seam, and each unjoined job refuses naming its job', async () => {
  const names = Object.keys(crypto).sort().join(' ')
  assert.match(names, /^CryptoRefusal checkStricter compareVersions cryptoSuite decodePublicKey /u)
  assert.match(names, / deriveKey digest encodePublicKey keyId keyedDigest loadCryptoSuite mac /u)
  assert.match(names, / mac open seal signLongLived signRequest verifyLongLived verifyRequest$/u)
  const bytes = new Uint8Array([1])
  const calls: [string, () => unknown][] = [
    ['signing.longLived', () => crypto.verifyLongLived([], bytes, [])],
    ['signing.request', () => crypto.checkStricter({})],
    ['sealing', () => crypto.seal({} as never, bytes, bytes)],
    ['sealing', () => crypto.open(() => undefined, bytes, bytes)],
    ['mac', () => crypto.mac({} as never, bytes)],
    ['keyedDigest', () => crypto.keyedDigest({} as never, bytes)],
    ['kdf', () => crypto.deriveKey({} as never, bytes, 'info', 32)],
    ['digest', () => crypto.digest(bytes)],
    ['signing.longLived', () => crypto.encodePublicKey('ml-dsa-65', {} as never)],
    ['signing.longLived', () => crypto.decodePublicKey({} as never)],
  ]
  for (const [job, call] of calls) {
    assert.throws(call, (error: unknown) => error instanceof CryptoRefusal && error.job === job)
  }
  await assert.rejects(crypto.signLongLived([], bytes), CryptoRefusal)
  await assert.rejects(crypto.signRequest({} as never, bytes), CryptoRefusal)
  assert.throws(() => {
    crypto.verifyRequest({} as never, bytes, { keyid: 'k', sig: '' })
  }, CryptoRefusal)
  assert.equal(new CryptoRefusal('sealing', 'One sentence.', 's1:env-live').kid, 's1:env-live')
  assert.match(crypto.keyId('ml-dsa-65', bytes), /^k1:[0-9a-f]{32}$/u)
  assert.notEqual(crypto.keyId('ml-dsa-65', bytes), crypto.keyId('ecdsa-p256-sha256', bytes))
})

// @obligation AC-1
void test('AC-1 FR-58: the crypto report schema accepts a full report and has no field for key material', () => {
  const check = schemaCheck('crypto-report')
  const report = {
    suite: '2026.12',
    floor: '2026.12',
    effectiveFloor: '2026.12',
    jobs: [{ job: 'sealing', algorithm: 'aes-256-gcm' }],
    stillAccepted: expectedSuite.stillAccepted,
    vendorSchemes: [{ name: 'github', algorithm: 'hmac-sha256', kind: 'vendor', inUse: true }],
    spare: null,
    spareText: 'no spare yet',
    connections: [],
    keys: [],
    relock: { running: false, keyId: null, remaining: 0 },
    singleLockRecords: 0,
    keyStore: { backend: 'filestore', persistent: true },
    strict: { floor: null, requestLocks: 1 },
    generatedAt: '2026-12-08T00:00:00Z',
  }
  assert.equal(check(report), true)
  assert.equal(check({ ...report, privateKey: 'x' }), false)
  assert.equal(check({ ...report, spareText: 'something else' }), false)
})

// @obligation AC-1
void test('AC-1 FR-52 FR-56 FR-57: enrolment needs the suite, plan.json takes a stricter crypto setting, the memory wire pages for the re-lock sweep', () => {
  const ajv = newAjv()
  ajv.addSchema(json('schema/common.json') as object)
  const enrol = ajv.compile(json('schema/enrol-request.json') as object)
  const request = { code: 'abc', public_key: 'AAAA' }
  assert.equal(enrol(request), false)
  assert.equal(enrol({ ...request, suite: '2026.12' }), true)
  assert.equal(enrol({ ...request, suite: '2026-12' }), false)
  const setting = (json('schema/plan.json') as { $defs: Record<string, object> }).$defs
    .cryptoSetting
  const strict = newAjv().compile(setting ?? {})
  assert.equal(strict({ floor: '2027.1', requestLocks: 2, rotation: { serverKey: '30d' } }), true)
  assert.equal(strict({ requestLocks: 3 }), false)
  assert.equal(strict({}), false)
  const tenant = { tenant: 'default' }
  const scan = {
    memory: 1,
    call: 'scanRelock',
    ...tenant,
    of: 'notes',
    subjectKind: 'person',
    limit: 100,
  }
  assert.equal(checkMemoryCall(scan).ok, true)
  assert.equal(checkMemoryCall({ ...scan, limit: 0 }).ok, false)
  const page = { memory: 1, call: 'scanRelock', records: [], done: true }
  assert.equal(checkMemoryCall(page).ok, true)
})
