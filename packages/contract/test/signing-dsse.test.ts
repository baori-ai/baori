import assert from 'node:assert/strict'
import { execFileSync } from 'node:child_process'
import { generateKeyPairSync, sign, type KeyObject } from 'node:crypto'
import { readFileSync } from 'node:fs'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'

import {
  auditLine,
  digestOf,
  keySet,
  loadTrustedRoot,
  matchesDigest,
  pae,
  refreshTrustedRoot,
  refusalCodes,
  signEnvelope,
  verifyEnvelope,
  verifyKeyless,
  type KeylessIdentity,
  type PayloadType,
  type PublicKeyRef,
  type SignatureScheme,
  type Verified,
} from '../src/signing/index.js'

const kitDir = new URL('../conformance/signing/', import.meta.url)
const readKit = (path: string): string => readFileSync(new URL(path, kitDir), 'utf8')

interface KitCase {
  name: string
  kind: 'envelope' | 'keyless' | 'refresh'
  payload_type: PayloadType
  keys?: string[]
  input?: string
  input_parts?: string[]
  file?: string
  root?: string
  current?: string
  identity?: KeylessIdentity
  now?: string
  verdict: 'accept' | 'refuse'
  code?: string
}
interface KitKey {
  keyid: string
  scheme: SignatureScheme
  public_key: string
}
const kit = JSON.parse(readKit('index.json')) as { keys: Record<string, KitKey>; cases: KitCase[] }
const refOf = (name: string): PublicKeyRef => {
  const key = kit.keys[name]
  assert.ok(key !== undefined, name)
  return { keyid: key.keyid, scheme: key.scheme, publicKeyPem: key.public_key }
}
const inputOf = (one: KitCase): string =>
  one.input ?? one.input_parts?.join('.') ?? readKit(one.file ?? '')
const DS: PayloadType = 'application/vnd.baori.c9.desired-state.v1+json'

/** Runs one kit case through the TypeScript verifier and gives its verdict and code. */
const runCase = async (one: KitCase): Promise<{ verdict: string; code?: string | undefined }> => {
  const now = new Date(one.now ?? Date.now())
  let result: { ok: boolean; refusal?: { code: string } }
  if (one.kind === 'envelope') {
    const keys = (one.keys ?? []).map(refOf)
    result = await verifyEnvelope(inputOf(one), { payloadType: one.payload_type, keys })
  } else if (one.kind === 'keyless') {
    const trustedRoot = new Uint8Array(Buffer.from(readKit(one.root ?? '')))
    const identity = one.identity
    assert.ok(identity !== undefined, one.name)
    result = await verifyKeyless(inputOf(one), {
      payloadType: one.payload_type,
      keyless: { identity, trustedRoot },
      now,
    })
  } else {
    const current = loadTrustedRoot(Buffer.from(readKit(one.current ?? '')))
    assert.ok(current.ok)
    result = await refreshTrustedRoot(current.root, inputOf(one), now)
  }
  return result.ok ? { verdict: 'accept' } : { verdict: 'refuse', code: result.refusal?.code }
}

// @obligation AC-23
// @obligation AC-24
// @obligation AC-25
// @obligation AC-29
// @obligation AC-30
// @obligation AC-31
void test('I3-c-ts AC-23 AC-24 AC-25 AC-29 AC-30 AC-31: every signing kit case gives its verdict and code in TypeScript', async () => {
  assert.ok(kit.cases.length >= 30)
  for (const one of kit.cases) {
    const want =
      one.verdict === 'accept' ? { verdict: 'accept' } : { verdict: 'refuse', code: one.code }
    assert.deepEqual(await runCase(one), want, one.name)
  }
  const covered = new Set(kit.cases.map((one) => one.code))
  for (const code of refusalCodes) assert.ok(covered.has(code), `the kit has no case for ${code}`)
})

const p256 = (): { privateKey: KeyObject; pem: string } => {
  const { privateKey, publicKey } = generateKeyPairSync('ec', { namedCurve: 'P-256' })
  return { privateKey, pem: publicKey.export({ format: 'pem', type: 'spki' }) }
}
const payload = Buffer.from('{"environment":"production"}')

// @obligation AC-20
void test('I3-a-ts AC-20: P-256 verifies with ASN.1 and P1363 signatures', async () => {
  const { privateKey, pem } = p256()
  const keys = [{ keyid: 'k1', scheme: 'ecdsa-p256-sha256' as const, publicKeyPem: pem }]
  const envelope = signEnvelope(DS, payload, {
    keyid: 'k1',
    scheme: 'ecdsa-p256-sha256',
    privateKey,
  })
  const der = await verifyEnvelope<{ environment: string }>(JSON.stringify(envelope), {
    payloadType: DS,
    keys,
  })
  assert.ok(der.ok)
  assert.equal(der.payload.environment, 'production')
  assert.deepEqual(Buffer.from(der.bytes), payload)
  assert.equal(der.keyid, 'k1')
  const p1363 = sign('sha256', pae(DS, payload), { key: privateKey, dsaEncoding: 'ieee-p1363' })
  const raw = { ...envelope, signatures: [{ keyid: 'k1', sig: p1363.toString('base64') }] }
  assert.ok((await verifyEnvelope(Buffer.from(JSON.stringify(raw)), { payloadType: DS, keys })).ok)
})

// @obligation AC-21
void test('I3-a-ts AC-21: RSA-2048 verifies under its declared scheme', async () => {
  for (const scheme of ['rsa-pkcs1v15-sha256', 'rsa-pss-sha256'] as const) {
    const { privateKey, publicKey } = generateKeyPairSync('rsa', { modulusLength: 2048 })
    const publicKeyPem = publicKey.export({ format: 'pem', type: 'spki' })
    const envelope = signEnvelope(DS, payload, { keyid: scheme, scheme, privateKey })
    const result: Verified<unknown> = await verifyEnvelope(JSON.stringify(envelope), {
      payloadType: DS,
      keys: [{ keyid: scheme, scheme, publicKeyPem }],
    })
    assert.ok(result.ok, scheme)
  }
})

// @obligation AC-29
void test('I3-c-ts AC-29: key boundaries: only P-256 and RSA of at least 2048 bits whose declared scheme fits', () => {
  const pemOf = (key: KeyObject): string => key.export({ format: 'pem', type: 'spki' })
  const rsa = (bits: number): string =>
    pemOf(generateKeyPairSync('rsa', { modulusLength: bits }).publicKey)
  const rsa2048 = rsa(2048)
  const entry = (
    publicKeyPem: string,
    scheme: SignatureScheme = 'rsa-pkcs1v15-sha256',
  ): PublicKeyRef => ({ keyid: 'k', scheme, publicKeyPem })
  assert.ok(keySet([entry(rsa2048)]).ok)
  assert.ok(keySet([entry(rsa(3072), 'rsa-pss-sha256')]).ok)
  const refused = [
    entry(rsa(1024)),
    entry(rsa(2047)),
    entry(pemOf(generateKeyPairSync('ec', { namedCurve: 'P-384' }).publicKey), 'ecdsa-p256-sha256'),
    entry(pemOf(generateKeyPairSync('ed25519').publicKey), 'ecdsa-p256-sha256'),
    entry(rsa2048, 'ecdsa-p256-sha256'),
    entry(p256().pem, 'rsa-pkcs1v15-sha256'),
    entry(rsa2048, 'rsa-sha1' as SignatureScheme),
    entry('not a key'),
    entry('-----BEGIN PUBLIC KEY-----\nAAAA\n-----END PUBLIC KEY-----\n'),
  ]
  for (const one of refused) {
    const set = keySet([one])
    assert.equal(
      set.ok ? 'accepted' : set.refusal.code,
      'unsupported-key',
      one.publicKeyPem.slice(0, 40),
    )
  }
  const twice = keySet([entry(rsa2048), entry(rsa2048)])
  assert.equal(twice.ok, false, 'a keyid named twice is refused')
})

// @obligation AC-34
void test('I3-c-ts AC-34: exact-byte hashing', () => {
  const release = Buffer.from('{"release_id":"R-01M89HTRXP29V1Q0SWGP814FR5","sequence":1}\n')
  const copy = Buffer.from(`${JSON.stringify(JSON.parse(release.toString()), null, 2)}\n`)
  assert.match(digestOf(release), /^sha256:[0-9a-f]{64}$/u)
  assert.notEqual(digestOf(release), digestOf(copy))
  assert.ok(matchesDigest(release, digestOf(release)))
  assert.equal(matchesDigest(copy, digestOf(release)), false)
})

// @obligation AC-35
void test('I3-c-ts AC-35: refusals leak nothing', async () => {
  const canary = 'CANARY-7f3a'
  const { privateKey } = p256()
  const body = Buffer.from(`{"secret":"${canary}"}`)
  const envelope = signEnvelope(DS, body, {
    keyid: 'other',
    scheme: 'ecdsa-p256-sha256',
    privateKey,
  })
  const keys = [
    {
      keyid: canary,
      scheme: 'ecdsa-p256-sha256' as const,
      publicKeyPem: `-----BEGIN PUBLIC KEY-----\n${canary}\n-----END PUBLIC KEY-----\n`,
    },
  ]
  const results: Verified<unknown>[] = [
    await verifyEnvelope(JSON.stringify(envelope), { payloadType: DS, keys }),
    await verifyEnvelope(JSON.stringify(envelope), { payloadType: DS, keys: [] }),
    await verifyEnvelope(`${canary}.${canary}.${canary}`, { payloadType: DS }),
    await verifyEnvelope(JSON.stringify(envelope), { payloadType: DS }),
    await verifyEnvelope(JSON.stringify({ ...envelope, payloadType: canary }), { payloadType: DS }),
  ]
  for (const result of results) {
    assert.ok(!result.ok)
    assert.equal(JSON.stringify(result).includes(canary), false)
    assert.equal(
      /\/|BEGIN|[A-Za-z0-9+/]{40}/u.test(result.refusal.sentence),
      false,
      result.refusal.sentence,
    )
    const line = JSON.parse(
      auditLine(result.refusal, { documentType: DS, keyid: 'other' }, new Date(0)),
    ) as Record<string, string>
    assert.deepEqual(Object.keys(line), ['code', 'document_type', 'keyid', 'at'])
    assert.equal(line.at, '1970-01-01T00:00:00.000Z')
  }
  const noisy = auditLine(
    results[0]?.ok === false ? results[0].refusal : { code: 'wrong-key', sentence: '' },
    { documentType: 'a\nb"c', keyid: 'k\u0000' },
    new Date(0),
  )
  assert.equal(noisy.includes('\\n'), false)
})

// @obligation AC-25
void test('I3-c-ts AC-25: verify returns refusals and never throws on odd input', async () => {
  const { privateKey, pem } = p256()
  const keys = [{ keyid: 'k', scheme: 'ecdsa-p256-sha256' as const, publicKeyPem: pem }]
  const signed = (body: Buffer): string =>
    JSON.stringify(signEnvelope(DS, body, { keyid: 'k', scheme: 'ecdsa-p256-sha256', privateKey }))
  const odd: [string | Uint8Array, string][] = [
    [new Uint8Array([0xff, 0xfe]), 'malformed-envelope'],
    ['null', 'malformed-envelope'],
    ['{"payloadType":"x","payload":"e30=","signatures":[null]}', 'malformed-envelope'],
    [
      '{"payloadType":"x","payload":"e30=","signatures":[{"keyid":1,"sig":"AAAA"}]}',
      'malformed-envelope',
    ],
    [
      JSON.stringify({
        payloadType: DS,
        payload: 'e30=',
        signatures: Array(9).fill({ keyid: 'k', sig: 'AAAA' }),
      }),
      'malformed-envelope',
    ],
    [signed(Buffer.from('not json')), 'malformed-envelope'],
    [signed(Buffer.from([0xff])), 'malformed-envelope'],
    [
      JSON.stringify({ payloadType: DS, payload: 'e30=', signatures: [{ sig: 'AAAA' }] }),
      'wrong-key',
    ],
  ]
  for (const [raw, code] of odd) {
    const result: Verified<unknown> = await verifyEnvelope(raw, { payloadType: DS, keys })
    assert.equal(result.ok ? 'accepted' : result.refusal.code, code, String(raw))
  }
})

// @obligation AC-19
void test('I3-a-ts AC-19: signing is a separate subpath', () => {
  const probe = (target: string): boolean => {
    const script = `import { createRequire } from 'node:module'; await import(${JSON.stringify(target)}); const r = createRequire(import.meta.url); console.log(Object.keys(r.cache).some((k) => k.includes('@sigstore/verify')))`
    const out = execFileSync(
      process.execPath,
      ['--import', 'tsx', '--input-type=module', '-e', script],
      { encoding: 'utf8', env: { ...process.env, NODE_OPTIONS: '' } },
    )
    return out.trim() === 'true'
  }
  assert.equal(probe(fileURLToPath(new URL('../src/index.ts', import.meta.url))), false)
  assert.equal(probe(fileURLToPath(new URL('../src/signing/index.ts', import.meta.url))), true)
})
