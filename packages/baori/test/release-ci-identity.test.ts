import assert from 'node:assert/strict'
import { writeFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

import { ciOriginOf, ciPins } from '../src/release/ci/identity.js'
import { ciTokenSource } from '../src/release/ci/oidc.js'
import { fulcioClaims } from '../src/release/keyless/der.js'
import { rootFor, settingOf } from '../src/release/keyless/endpoints.js'
import { checkKeyless } from '../src/release/keyless/signer.js'
import { shippedRoot } from '../src/road/trusted-root.js'
import { scratchProject } from './release/release-projects.js'

const F = '1.3.6.1.4.1.57264.1.'
const jwt = (claims: object): string =>
  ['{}', JSON.stringify(claims), 'sig']
    .map((one) => Buffer.from(one).toString('base64url'))
    .join('.')
const envOf =
  (values: Record<string, string>) =>
  (name: string): string | undefined =>
    values[name]
const noFetch: typeof fetch = () => Promise.reject(new Error('no fetch was expected'))
const github = {
  GITHUB_ACTIONS: 'true',
  ACTIONS_ID_TOKEN_REQUEST_URL: 'https://token.fake.test/t?api-version=2.0',
  ACTIONS_ID_TOKEN_REQUEST_TOKEN: 'request-token',
}

void test('EF-19 AC-30: GitHub asks its token endpoint for audience sigstore; GitLab reads SIGSTORE_ID_TOKEN', async () => {
  const asked: string[] = []
  const answering = (value: unknown, status = 200): typeof fetch =>
    ((url: string, init: RequestInit) => {
      asked.push(url, String((init.headers as Record<string, string>).authorization))
      return Promise.resolve(Response.json({ value }, { status }))
    }) as typeof fetch
  const good = jwt({ sub: 'repo:acme/x', aud: 'sigstore' })
  const source = ciTokenSource(envOf(github), answering(good))
  assert.equal(source?.provider, 'github')
  assert.equal(await source.token(), good)
  assert.deepEqual(asked, [
    'https://token.fake.test/t?api-version=2.0&audience=sigstore',
    'bearer request-token',
  ])
  const gitlab = ciTokenSource(envOf({ GITLAB_CI: 'true', SIGSTORE_ID_TOKEN: good }), noFetch)
  assert.equal(await gitlab?.token(), good)
  for (const partial of [
    { ...github, ACTIONS_ID_TOKEN_REQUEST_TOKEN: '' },
    { GITLAB_CI: 'true' },
    {},
  ])
    assert.equal(ciTokenSource(envOf(partial), noFetch), undefined)
  const refusals: [typeof fetch, RegExp][] = [
    [answering(jwt({ sub: 'x', aud: 'npm' })), /not for audience sigstore/u],
    [answering('not-a-token'), /not a JWT/u],
    [answering(good, 403), /id-token: write/u],
    [noFetch, /id-token: write/u],
  ]
  for (const [fetcher, says] of refusals)
    await assert.rejects(ciTokenSource(envOf(github), fetcher)?.token() ?? Promise.resolve(), says)
})

const githubClaims = new Map([
  [`${F}12`, 'https://github.com/acme/refund-helper'],
  [`${F}13`, 'a'.repeat(40)],
  [`${F}18`, 'https://github.com/acme/refund-helper/.github/workflows/release.yml@refs/heads/main'],
  [`${F}21`, 'https://github.com/acme/refund-helper/actions/runs/42/attempts/2'],
])

// @obligation AC-42
void test('EF-19 AC-42: source.ci, repository and commit come from the certificate claims, never the CI environment', () => {
  const saved = { ...process.env }
  Object.assign(process.env, {
    GITHUB_REPOSITORY: 'evil/other',
    GITHUB_RUN_ID: '1',
    GITHUB_SHA: 'f'.repeat(40),
  })
  try {
    assert.deepEqual(ciOriginOf('github', githubClaims), {
      ci: {
        provider: 'github',
        pipeline: 'release.yml',
        run: '42',
        run_url: 'https://github.com/acme/refund-helper/actions/runs/42',
      },
      repository: 'https://github.com/acme/refund-helper',
      commit: 'a'.repeat(40),
    })
  } finally {
    process.env = saved
  }
  const gitlab = new Map([
    [`${F}18`, 'https://gitlab.com/acme/x//.gitlab-ci.yml@refs/heads/main'],
    [`${F}21`, 'https://gitlab.com/acme/x/-/jobs/7'],
  ])
  assert.deepEqual(ciOriginOf('gitlab', gitlab).ci, {
    provider: 'gitlab',
    pipeline: '.gitlab-ci.yml',
    run: '7',
    run_url: 'https://gitlab.com/acme/x/-/jobs/7',
  })
  assert.throws(() => ciOriginOf('gitlab', new Map()), /names no run/u)
  const noPipeline = new Map([[`${F}21`, 'https://gitlab.com/acme/x/-/jobs/7']])
  assert.throws(() => ciOriginOf('gitlab', noPipeline), /names no pipeline/u)
})

// DER writing, enough for a certificate shell that holds only extensions.
const tlv = (tag: number, ...parts: Buffer[]): Buffer => {
  const body = Buffer.concat(parts)
  return Buffer.concat([Buffer.from([tag, body.length]), body])
}
const oid = (tail: number): Buffer =>
  Buffer.from([0x06, 0x0a, 0x2b, 6, 1, 4, 1, 0x83, 0xbf, 0x30, 1, tail])
const extension = (tail: number, value: Buffer): Buffer => tlv(0x30, oid(tail), tlv(0x04, value))

void test('EF-19: Fulcio claims are read as raw text for .1 to .6 and DER UTF8String after; anything else is skipped', () => {
  const extensions = tlv(
    0x30,
    extension(1, Buffer.from('https://issuer.test')),
    extension(12, tlv(0x0c, Buffer.from('repo'))),
    extension(13, Buffer.from('raw')),
  )
  const other = tlv(0x30, Buffer.from([0x06, 0x03, 0x55, 0x1d, 0x11]), tlv(0x04, Buffer.from('x')))
  const cert = tlv(
    0x30,
    tlv(0x30, tlv(0x02, Buffer.from([1])), tlv(0xa3, tlv(0x30, extensions.subarray(2), other))),
  )
  assert.deepEqual(
    [...fulcioClaims(cert)],
    [
      [`${F}1`, 'https://issuer.test'],
      [`${F}12`, 'repo'],
    ],
  )
  assert.deepEqual([...fulcioClaims(Buffer.from([0x30, 0x7f]))], [])
  assert.deepEqual([...fulcioClaims(tlv(0x30, tlv(0x30)))], [])
})

void test('EF-19: the endpoints and pins come from the trusted root and the trust policy, with one private setting', async () => {
  const scratch = scratchProject()
  try {
    const setting = settingOf(shippedRoot(), new Date('2026-11-26T10:00:00Z'))
    assert.deepEqual(
      [setting.fulcio, setting.rekor],
      ['https://fulcio.sigstore.dev', 'https://rekor.sigstore.dev'],
    )
    const bare = { ...shippedRoot(), sigstore: {} }
    assert.throws(() => settingOf(bare, new Date()), /names no Fulcio and Rekor/u)
    writeFileSync(join(scratch.root, 'root.json'), shippedRoot().bytes)
    writeFileSync(join(scratch.root, 'not-root.json'), '{}')
    const env = (path: string) => envOf({ BAORI_SIGSTORE_TRUSTED_ROOT: path })
    const never = () => assert.fail('the shipped root was read')
    assert.equal(rootFor(env('root.json'), scratch.root, never).digest, shippedRoot().digest)
    assert.equal(rootFor(envOf({}), scratch.root, shippedRoot).digest, shippedRoot().digest)
    assert.throws(() => rootFor(env('missing.json'), scratch.root, never), /not readable/u)
    assert.throws(
      () => rootFor(env('not-root.json'), scratch.root, never),
      /not a trusted root file/u,
    )
    assert.deepEqual(ciPins(scratch.root, 'github'), [
      {
        issuer: 'https://token.actions.githubusercontent.com',
        subjectUri:
          'https://github.com/acme/refund-helper/.github/workflows/release.yml@refs/heads/main',
        claims: { [`${F}15`]: '812345678', [`${F}17`]: '91234567' },
      },
    ])
    assert.deepEqual(ciPins(scratch.root, 'gitlab'), [])
    const against = { setting, pins: [], now: new Date() }
    await assert.rejects(
      checkKeyless(new Uint8Array(), 'x' as never, against),
      /no keyless CI identity/u,
    )
    writeFileSync(join(scratch.root, '.baori/trust/trust-policy.json'), '{"doc_type":"other"}')
    assert.throws(() => ciPins(scratch.root, 'github'), /does not match the trust policy schema/u)
    writeFileSync(join(scratch.root, '.baori/trust/trust-policy.json'), 'not json')
    assert.throws(() => ciPins(scratch.root, 'github'), /missing or not JSON/u)
  } finally {
    scratch.drop()
  }
})
