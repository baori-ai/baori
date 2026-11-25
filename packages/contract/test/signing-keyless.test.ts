import assert from 'node:assert/strict'
import { createHash, generateKeyPairSync } from 'node:crypto'
import { existsSync, readFileSync } from 'node:fs'
import net from 'node:net'
import { test } from 'node:test'

import {
  fulcioSourceRepositoryIdentifier as REPO_ID,
  fulcioSourceRepositoryOwnerIdentifier as OWNER_ID,
  loadTrustedRoot,
  refreshTrustedRoot,
  rootDueForRenewal,
  rootInForce,
  signEnvelope,
  trustedRootRef,
  verifyKeyless,
  type KeylessIdentity,
  type LoadedRoot,
  type PayloadType,
  type Verified,
} from '../src/signing/index.js'
import { claimsOf, matchIdentity } from '../src/signing/keyless.js'

const file = (path: string): Buffer => readFileSync(new URL(path, import.meta.url))
const shipped = file('../trust/sigstore-trusted-root.json')
const kitRoot = file('../conformance/signing/roots/current.json')
const bundle = file('../conformance/signing/keyless/sigstore-js-2.0.0-provenance.sigstore.json')
const IN_TOTO = 'application/vnd.in-toto+json' as PayloadType
const SAN = 'https://github.com/sigstore/sigstore-js/.github/workflows/release.yml@refs/heads/main'
const pin: KeylessIdentity = {
  issuer: 'https://token.actions.githubusercontent.com',
  subjectUri: SAN,
  claims: {
    '1.3.6.1.4.1.57264.1.12': 'https://github.com/sigstore/sigstore-js',
    [REPO_ID]: '495574555',
    [OWNER_ID]: '71096353',
  },
}
const NOW = new Date('2026-11-25T12:00:00Z')
const verify = (
  identity: KeylessIdentity,
  options: { root?: Uint8Array; now?: Date; raw?: Uint8Array | string } = {},
): Promise<Verified<unknown>> =>
  verifyKeyless(options.raw ?? bundle, {
    payloadType: IN_TOTO,
    keyless: { identity, trustedRoot: options.root ?? shipped },
    now: options.now ?? NOW,
  })
const codeOf = (result: Verified<unknown>): string => (result.ok ? 'accepted' : result.refusal.code)
const loaded = (raw: Uint8Array): LoadedRoot => {
  const result = loadTrustedRoot(raw)
  assert.ok(result.ok)
  return result.root
}

// @obligation AC-22
void test('I3-a-ts AC-22: keyless verifies offline against the shipped root and the exact pin', async (t) => {
  const reached: string[] = []
  t.mock.method(net.Socket.prototype, 'connect', function blocked(this: net.Socket) {
    reached.push('socket')
    throw new Error('The network is blocked in this test.')
  })
  t.mock.method(globalThis, 'fetch', () => {
    reached.push('fetch')
    throw new Error('The network is blocked in this test.')
  })
  const result = await verify(pin)
  assert.ok(result.ok, codeOf(result))
  assert.equal(result.keyid, SAN)
  assert.equal((result.payload as { _type: string })._type, 'https://in-toto.io/Statement/v1')
  assert.deepEqual(reached, [])
})

// @obligation AC-26
void test('I3-c-ts AC-26: root expiry boundary on an injected clock', async () => {
  const root = loaded(shipped)
  const at = new Date(root.expires_at)
  assert.equal(codeOf(await verify(pin, { now: at })), 'accepted')
  assert.equal(
    codeOf(await verify(pin, { now: new Date(at.getTime() + 1000) })),
    'trusted-root-expired',
  )
  assert.equal(
    codeOf(await verify(pin, { root: Buffer.from('not a root') })),
    'trusted-root-expired',
  )
  const broken = {
    ...(JSON.parse(shipped.toString()) as object),
    sigstore_trusted_root: {
      certificateAuthorities: [{ certChain: { certificates: [{ rawBytes: 'AAAA' }] } }],
    },
  }
  assert.equal(
    codeOf(await verify(pin, { root: Buffer.from(JSON.stringify(broken)) })),
    'trusted-root-expired',
  )
})

// @obligation AC-28
void test('I3-c-ts AC-28: identity is exact, never by prefix or pattern', async () => {
  const withClaims = (claims: Record<string, string>): KeylessIdentity => ({
    ...pin,
    claims: { ...pin.claims, ...claims },
  })
  const omit = Object.fromEntries(
    Object.entries(pin.claims).filter(([oid]) => oid !== REPO_ID && oid !== OWNER_ID),
  )
  const cases: [KeylessIdentity, string][] = [
    [withClaims({ [REPO_ID]: '495574556' }), 'identity-name-only'],
    [withClaims({ [OWNER_ID]: '7109635' }), 'identity-name-only'],
    [{ ...pin, claims: omit }, 'identity-name-only'],
    [{ ...pin, issuer: 'https://token.actions.githubusercontent.com/' }, 'identity-mismatch'],
    [
      { ...pin, subjectUri: 'https://github.com/sigstore/sigstore-js/.github/workflows/' },
      'identity-mismatch',
    ],
    [{ ...pin, subjectUri: '.*' }, 'identity-mismatch'],
    [
      withClaims({ '1.3.6.1.4.1.57264.1.12': 'https://github.com/sigstore/sigstore-' }),
      'identity-mismatch',
    ],
    [withClaims({ '1.3.6.1.4.1.57264.1.4': 'Release2' }), 'identity-mismatch'],
  ]
  for (const [identity, code] of cases)
    assert.equal(codeOf(await verify(identity)), code, JSON.stringify(identity))
  const noPin = await verifyKeyless(bundle, { payloadType: IN_TOTO, now: NOW })
  assert.equal(codeOf(noPin), 'identity-name-only')
  assert.equal(codeOf(await verify(pin, { raw: 'a.b.c' })), 'jws-refused')
  assert.equal(codeOf(await verify(pin, { raw: '{"mediaType":"x"}' })), 'malformed-envelope')
  const message = { ...(JSON.parse(bundle.toString()) as Record<string, unknown>) }
  delete message.dsseEnvelope
  message.messageSignature = {
    messageDigest: { algorithm: 'SHA2_256', digest: 'AA==' },
    signature: 'AA==',
  }
  assert.equal(codeOf(await verify(pin, { raw: JSON.stringify(message) })), 'malformed-envelope')
})

const signer = generateKeyPairSync('ec', { namedCurve: 'P-256' })
const signerEntry = {
  keyid: 'root-test',
  scheme: 'ecdsa-p256-sha256',
  public_key: signer.publicKey.export({ format: 'pem', type: 'spki' }),
}
const rootBytes = (serial: number, expiresAt: string): Buffer => {
  const sigstore = (JSON.parse(shipped.toString()) as { sigstore_trusted_root: unknown })
    .sigstore_trusted_root
  return Buffer.from(
    JSON.stringify({
      serial,
      expires_at: expiresAt,
      signers: [signerEntry],
      sigstore_trusted_root: sigstore,
    }),
  )
}
const offer = (bytes: Uint8Array | string, key = signer.privateKey): string => {
  const payload = {
    contract_version: '1',
    trusted_root: typeof bytes === 'string' ? bytes : Buffer.from(bytes).toString('base64'),
  }
  const type = 'application/vnd.baori.c9.trusted-root.v1+json'
  return JSON.stringify(
    signEnvelope(type, Buffer.from(JSON.stringify(payload)), {
      keyid: 'root-test',
      scheme: 'ecdsa-p256-sha256',
      privateKey: key,
    }),
  )
}

// @obligation AC-27
void test('I3-c-ts AC-27: the root only moves forward', async () => {
  const current = loaded(rootBytes(2, '2027-11-25T00:00:00Z'))
  const outsider = generateKeyPairSync('ec', { namedCurve: 'P-256' }).privateKey
  const refusals: [string, string][] = [
    [offer(rootBytes(2, '2028-01-01T00:00:00Z')), 'trusted-root-older'],
    [offer(rootBytes(1, '2028-01-01T00:00:00Z')), 'trusted-root-older'],
    [offer(rootBytes(3, '2026-11-25T12:00:00Z')), 'trusted-root-expired'],
    [offer(rootBytes(3, '2028-01-01T00:00:00Z'), outsider), 'trusted-root-older'],
    [offer('%%%'), 'trusted-root-older'],
    [offer(Buffer.from('{"serial":0}')), 'trusted-root-older'],
    ['not an envelope', 'malformed-envelope'],
    ['a.b.c', 'jws-refused'],
  ]
  for (const [raw, code] of refusals) {
    const result = await refreshTrustedRoot(current, raw, NOW)
    assert.equal(result.ok ? 'accepted' : result.refusal.code, code)
  }
  const accepted = await refreshTrustedRoot(
    current,
    offer(rootBytes(3, '2028-01-01T00:00:00Z')),
    NOW,
  )
  assert.ok(accepted.ok)
  assert.equal(accepted.root.serial, 3)
  const shippedRoot = loaded(shipped)
  assert.equal(
    rootInForce(shippedRoot, accepted.root),
    accepted.root,
    'never reset to the shipped root',
  )
  assert.equal(rootInForce(shippedRoot), shippedRoot)
  const newerShipped = loaded(rootBytes(4, '2028-06-01T00:00:00Z'))
  assert.equal(rootInForce(newerShipped, accepted.root), newerShipped)
  assert.deepEqual(trustedRootRef(accepted.root), {
    serial: 3,
    expires_at: '2028-01-01T00:00:00Z',
    digest: accepted.root.digest,
  })
  assert.equal(loaded(kitRoot).serial, 2)
})

/** The sha256 of trust/sigstore-trusted-root.json; the Go copy in runtime/internal/dsse/keyless must hold the same bytes. */
const SHIPPED_ROOT_SHA256 = '4eecb5f1875b692c9ec0fbc8d4a62d06a39200dd9adc699c89362a1107bab895'

// @obligation AC-37
void test('I3-c-ts AC-37: the shipped root is pinned and fresh', () => {
  const pkg = JSON.parse(file('../package.json').toString()) as {
    dependencies: Record<string, string>
  }
  assert.match(
    pkg.dependencies['@sigstore/verify'] ?? '',
    /^[0-9]+\.[0-9]+\.[0-9]+$/u,
    '@sigstore/verify is an exact pin',
  )
  const lock = JSON.parse(file('../../../package-lock.json').toString()) as {
    packages: Record<string, { version?: string }>
  }
  assert.equal(
    lock.packages['node_modules/@sigstore/verify']?.version,
    pkg.dependencies['@sigstore/verify'],
  )
  assert.equal(createHash('sha256').update(shipped).digest('hex'), SHIPPED_ROOT_SHA256)
  const goCopy = new URL(
    '../../../runtime/internal/dsse/keyless/sigstore-trusted-root.json',
    import.meta.url,
  )
  if (existsSync(goCopy))
    assert.equal(
      createHash('sha256').update(readFileSync(goCopy)).digest('hex'),
      SHIPPED_ROOT_SHA256,
    )
  const root = loaded(shipped)
  const today = new Date(process.env.BAORI_TODAY ?? Date.now())
  assert.equal(
    rootDueForRenewal(root, today),
    false,
    'The shipped trusted root expires within 90 days; ship a newer one.',
  )
  const expires = Date.parse(root.expires_at)
  assert.equal(rootDueForRenewal(root, new Date(expires - 89 * 86_400_000)), true)
  assert.equal(rootDueForRenewal(root, new Date(expires - 91 * 86_400_000)), false)
})

// @obligation AC-28
void test('I3-c-ts AC-28: claims are read exactly from the certificate extension bytes', async () => {
  const der = (text: string): Buffer => {
    const body = Buffer.from(text)
    const head = body.length < 0x80 ? [0x0c, body.length] : [0x0c, 0x81, body.length]
    return Buffer.concat([Buffer.from(head), body])
  }
  const oid = (tail: string, value: Buffer): { oid?: { id: number[] }; value: Buffer } => ({
    oid: { id: `1.3.6.1.4.1.57264.1.${tail}`.split('.').map(Number) },
    value,
  })
  const long = 'x'.repeat(200)
  const signer = {
    key: generateKeyPairSync('ec', { namedCurve: 'P-256' }).publicKey,
    identity: {
      oids: [
        oid('5', Buffer.from('owner/repo')),
        oid('9', der(long)),
        oid('15', der('42')),
        oid('16', Buffer.from([0x13, 0x01, 0x41])),
        oid('17', Buffer.from([0x0c, 0x05, 0x41])),
        oid('18', Buffer.from([0x0c])),
        { oid: { id: [2, 5, 29, 17] }, value: Buffer.from('ignored') },
        { value: Buffer.from('no oid') },
      ],
    },
  }
  const claims = claimsOf(signer as unknown as Parameters<typeof claimsOf>[0])
  assert.deepEqual(Object.fromEntries(claims), {
    '1.3.6.1.4.1.57264.1.5': 'owner/repo',
    '1.3.6.1.4.1.57264.1.9': long,
    [REPO_ID]: '42',
  })
  assert.equal(claimsOf({ key: signer.key }).size, 0)
  assert.equal(matchIdentity(pin, { key: signer.key }), 'identity-mismatch')
  const today = await verifyKeyless(bundle, {
    payloadType: IN_TOTO,
    keyless: { identity: pin, trustedRoot: shipped },
  })
  assert.ok(today.ok, 'with no injected clock the shipped root holds today')
})

// @obligation AC-27
void test('I3-c-ts AC-27: a refresh payload that is not an object or a root that cannot be read is refused', async () => {
  const current = loaded(rootBytes(2, '2027-11-25T00:00:00Z'))
  const type = 'application/vnd.baori.c9.trusted-root.v1+json'
  const key = {
    keyid: 'root-test',
    scheme: 'ecdsa-p256-sha256' as const,
    privateKey: signer.privateKey,
  }
  const number = JSON.stringify(signEnvelope(type, Buffer.from('5'), key))
  const result = await refreshTrustedRoot(current, number, NOW)
  assert.equal(result.ok ? 'accepted' : result.refusal.code, 'trusted-root-older')
  const base = '"serial":1,"expires_at":"2027-01-01T00:00:00Z","sigstore_trusted_root":{}'
  for (const signers of ['{}', '[{"keyid":1,"scheme":"x","public_key":"y"}]', '[null]']) {
    assert.equal(loadTrustedRoot(Buffer.from(`{${base},"signers":${signers}}`)).ok, false, signers)
  }
  assert.ok(loadTrustedRoot(Buffer.from(`{${base},"signers":[]}`)).ok)
  const badTime = base.replace('T00:00:00Z', '')
  assert.equal(loadTrustedRoot(Buffer.from(`{${badTime},"signers":[]}`)).ok, false)
  assert.equal(loadTrustedRoot(Buffer.from('[]')).ok, false)
})
