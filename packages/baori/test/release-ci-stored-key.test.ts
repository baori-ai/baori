import assert from 'node:assert/strict'
import { generateKeyPairSync } from 'node:crypto'
import { existsSync, readFileSync, writeFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

import { digestOf } from '@baori/contract/signing'

import { releaseCommand } from '../src/cli/release/release-command.js'
import { releaseFlagsOf } from '../src/cli/release/release-flags.js'
import { desiredSignerOf } from '../src/release/ci/ci-signers.js'
import { ciPins } from '../src/release/ci/identity.js'
import { ciTokenSource, type CiCommand } from '../src/release/ci/oidc.js'
import { storedKeyOf } from '../src/release/ci/stored-key.js'
import { writeServerRecord } from '../src/road/record.js'
import { roadClientFor } from '../src/road/client.js'
import { keep } from './cli-support.js'
import { commandSeams, scratchProject, shopProject } from './release/release-projects.js'
import { testKey, withReleaseLocks } from './release/release-support.js'
import { fakeNetwork, origin } from './road/road-support.js'

const jwt = (claims: object): string =>
  ['{}', JSON.stringify(claims), 'sig']
    .map((one) => Buffer.from(one).toString('base64url'))
    .join('.')
const envOf =
  (values: Record<string, string>) =>
  (name: string): string | undefined =>
    values[name]
const noFetch: typeof fetch = () => Promise.reject(new Error('no fetch was expected'))
const noCommand: CiCommand = () => Promise.reject(new Error('no command was expected'))

const stored = () => {
  const pair = generateKeyPairSync('ec', { namedCurve: 'prime256v1' })
  const pem = pair.privateKey.export({ type: 'pkcs8', format: 'pem' })
  const der = pair.privateKey.export({ type: 'pkcs8', format: 'der' })
  const spki = pair.publicKey.export({ type: 'spki', format: 'der' })
  return { pem, der, spki, keyid: digestOf(spki) }
}

/** Every form the private key could leak in: its PEM, its body, the base64 of its DER, the base64 of its PEM. */
const leaks = (key: ReturnType<typeof stored>): string[] => [
  key.pem,
  key.pem.split('\n')[1] ?? '',
  key.der.toString('base64'),
  Buffer.from(key.pem).toString('base64'),
]

const circleEnv = (secret: string): Record<string, string> => ({
  CIRCLECI: 'true',
  CIRCLE_JOB: 'build',
  CIRCLE_WORKFLOW_ID: 'wf-1',
  CIRCLE_BUILD_URL: 'https://circleci.com/gh/acme/shop/42',
  BAORI_CI_SIGNING_KEY: secret,
})

async function ciRun(env: Record<string, string>, connected = false) {
  const scratch = shopProject(testKey('ec'))
  const network = fakeNetwork((request) =>
    request.method === 'GET' ? { status: 200, body: [] } : { status: 201 },
  )
  const seams = commandSeams(scratch)
  const io = keep(scratch.root)
  if (connected)
    await writeServerRecord(scratch.root, {
      origin,
      policyDigest: scratch.policy,
      recordedAt: '2026-11-26T09:00:00.000Z',
      server: '5e'.repeat(32),
    })
  const road = (record: Parameters<typeof roadClientFor>[0]) => roadClientFor(record, network.fetch)
  let thrown = ''
  let code = -1
  try {
    code = await releaseCommand(releaseFlagsOf(['--ci']), io, {
      ...seams,
      env: withReleaseLocks(envOf(env)),
      fetch: noFetch,
      keyless: { command: noCommand },
      ...(connected ? { road } : {}),
    })
  } catch (error) {
    thrown = error instanceof Error ? error.message : ''
  }
  const line =
    io.lines.length === 1 ? (JSON.parse(io.lines[0] ?? '') as Record<string, unknown>) : {}
  const out = [...io.lines, thrown].join('\n')
  const files = existsSync(join(scratch.root, '.baori/ship/1'))
  return { code, line, out, files, log: network.log, scratch }
}

// @obligation AC-60
void test('AC-60: a CircleCI job with a stored key signs a release that verifies, and no key form reaches stdout', async () => {
  const key = stored()
  const run = await ciRun(circleEnv(key.pem))
  try {
    assert.equal(run.code, 0, run.out)
    assert.equal(run.files, true)
    assert.equal(run.line.signer, 'stored-key')
    assert.equal(run.line.keyid, key.keyid)
    assert.equal(run.line.fallback, undefined)
    for (const secret of leaks(key)) assert.equal(run.out.includes(secret), false)
    const release = JSON.parse(
      readFileSync(join(run.scratch.root, '.baori/ship/1/release.json'), 'utf8'),
    ) as { source: { ci: { provider: string; run: string; pipeline: string } } }
    assert.deepEqual(
      [release.source.ci.provider, release.source.ci.run, release.source.ci.pipeline],
      ['circleci', 'wf-1', 'build'],
    )
  } finally {
    run.scratch.drop()
  }
})

// @obligation AC-60
void test('AC-60: a stored-key release prints signer stored-key with its keyid and never the private key', async () => {
  const key = stored()
  const run = await ciRun(circleEnv(key.pem))
  try {
    assert.equal(run.code, 0, run.out)
    assert.equal(run.line.signer, 'stored-key')
    assert.equal(run.line.keyid, key.keyid)
    assert.notEqual(run.line.signer, 'test-key')
    assert.equal(run.line.fallback, undefined)
    for (const secret of leaks(key)) assert.equal(run.out.includes(secret), false)
  } finally {
    run.scratch.drop()
  }
})

// @obligation AC-60
void test('AC-60: a Buildkite job and a job on another provider sign with the stored key too, in any accepted form', async () => {
  const key = stored()
  const forms = [
    { BUILDKITE: 'true', BUILDKITE_PIPELINE_SLUG: 'shop', BUILDKITE_BUILD_NUMBER: '7' },
    { JENKINS_URL: 'https://jenkins.example.com' },
  ]
  const secrets = [Buffer.from(key.pem).toString('base64'), key.pem.replace(/\n/gu, '\\n')]
  for (const [at, form] of forms.entries()) {
    const run = await ciRun({ ...form, BAORI_CI_SIGNING_KEY: secrets[at] ?? '' })
    try {
      assert.equal(run.code, 0, run.out)
      assert.equal(run.line.keyid, key.keyid)
      for (const secret of leaks(key)) assert.equal(run.out.includes(secret), false)
    } finally {
      run.scratch.drop()
    }
  }
})

// @obligation AC-60
void test('AC-60: an unreadable stored key and a failed signing say fixed words and never the key', async () => {
  const key = stored()
  const lines = key.pem.trim().split('\n')
  const body = lines[1] ?? ''
  const broken = [lines[0], body, 'not-base64-@@@', lines.at(-1)].join('\n')
  const bad = await ciRun(circleEnv(broken))
  try {
    assert.equal(bad.code, 1)
    assert.equal(bad.line.code, 'release-sign-failed')
    assert.equal(bad.files, false)
    for (const secret of [...leaks(key), body, 'not-base64'])
      assert.equal(bad.out.includes(secret), false)
  } finally {
    bad.scratch.drop()
  }
  const signer = storedKeyOf(envOf({ BAORI_CI_SIGNING_KEY: key.pem }))?.signer
  assert.ok(signer !== undefined)
  const failed = await signer.sign(null as never).then(
    () => '',
    (error: unknown) =>
      error instanceof Error
        ? `${error.message} ${JSON.stringify(error)} ${error.stack ?? ''}`
        : '',
  )
  assert.match(failed, /could not sign/u)
  for (const secret of leaks(key)) assert.equal(failed.includes(secret), false)
  assert.equal(JSON.stringify(signer).includes(body), false)
  const rsa = generateKeyPairSync('rsa', { modulusLength: 2048 })
  const pem = rsa.privateKey.export({ type: 'pkcs8', format: 'pem' })
  assert.throws(() => storedKeyOf(envOf({ BAORI_CI_SIGNING_KEY: pem })), /not a P-256 private key/u)
  assert.equal(storedKeyOf(envOf({})), undefined)
})

// @obligation AC-60
void test('AC-60: a stored-key release to a connected server signs the desired state with the stored key and does not stop with ci_identity_missing', async () => {
  const key = stored()
  const run = await ciRun(circleEnv(key.pem), true)
  try {
    assert.equal(run.code, 0, run.out)
    assert.notEqual(run.line.code, 'ci_identity_missing')
    assert.ok(run.log.some((one) => one.method === 'PUT'))
    for (const secret of leaks(key)) assert.equal(run.out.includes(secret), false)
    const chosen = () => Promise.reject(new Error('seam signer'))
    const signer = storedKeyOf(envOf({ BAORI_CI_SIGNING_KEY: key.pem }))?.signer
    assert.ok(signer !== undefined)
    assert.equal(
      await desiredSignerOf(
        { ci: true },
        () => Promise.resolve(signer),
        chosen,
      )('test', {
        root: '.',
        id: 'P-1',
      }),
      signer,
    )
    assert.throws(
      () => desiredSignerOf({ ci: true }, undefined, chosen),
      /ci_identity_missing|keyless/u,
    )
  } finally {
    run.scratch.drop()
  }
})

// @obligation AC-60
void test('AC-60: CircleCI and Buildkite hand out their tokens the documented way, for audience sigstore only', async () => {
  const good = jwt({ aud: 'sigstore', sub: 'x' })
  const asked: string[] = []
  const command: CiCommand = (name, args) => {
    asked.push(`${name} ${args.join(' ')}`)
    return Promise.resolve(good)
  }
  const circle = ciTokenSource(envOf({ CIRCLECI: 'true' }), noFetch, command)
  assert.ok(circle)
  assert.equal(circle.provider, 'circleci')
  assert.equal(await circle.token(), good)
  const buildkite = ciTokenSource(envOf({ BUILDKITE: 'true' }), noFetch, command)
  assert.ok(buildkite)
  assert.equal(buildkite.provider, 'buildkite')
  assert.equal(await buildkite.token(), good)
  assert.deepEqual(asked, [
    'circleci run oidc get --claims {"aud":"sigstore"}',
    'buildkite-agent oidc request-token --audience sigstore',
  ])
  const other = (): Promise<string> => Promise.resolve(jwt({ aud: 'npm' }))
  await assert.rejects(
    ciTokenSource(envOf({ BUILDKITE: 'true' }), noFetch, other)?.token() ?? Promise.resolve(),
    /not for audience sigstore/u,
  )
  await assert.rejects(
    ciTokenSource(envOf({ BUILDKITE: 'true' }), noFetch, noCommand)?.token() ?? Promise.resolve(),
    /gave no OIDC token/u,
  )
  const v3 = ciTokenSource(
    envOf({ CIRCLECI: 'true', CIRCLE_OIDC_TOKEN_V3: good }),
    noFetch,
    noCommand,
  )
  assert.equal(await v3?.token(), good)
  assert.equal(ciTokenSource(envOf({}), noFetch, noCommand), undefined)
})

// @obligation AC-60
void test('AC-60: the keyless pins of CircleCI and Buildkite come from the policy with the exact issuer', () => {
  const scratch = scratchProject()
  try {
    const file = join(scratch.root, '.baori/trust/trust-policy.json')
    const policy = JSON.parse(readFileSync(file, 'utf8')) as { ci_identities: unknown[] }
    const org = '0d1e2f3a-0b1c-4d2e-8f3a-4b5c6d7e8f90'
    const common = {
      signing: 'keyless',
      scope: ['test'],
      label: 'ci',
      added_at: '2026-11-26T09:00:00Z',
    }
    policy.ci_identities = [
      {
        ...common,
        provider: 'circleci',
        issuer: `https://oidc.circleci.com/org/${org}`,
        claims: {
          'oidc.circleci.com/project-id': 'proj-1',
          'oidc.circleci.com/pipeline-definition-id': 'def-1',
          'oidc.circleci.com/checkout-source': 'github.com/acme/shop',
        },
      },
      {
        ...common,
        provider: 'circleci',
        issuer: 'https://oidc.circleci.com/org/*',
        claims: {
          'oidc.circleci.com/project-id': 'p',
          'oidc.circleci.com/pipeline-definition-id': 'd',
          a: 'b',
        },
      },
      {
        ...common,
        provider: 'buildkite',
        issuer: 'https://agent.buildkite.com',
        claims: { organization_slug: 'acme', pipeline_slug: 'shop', build_branch: 'main' },
      },
    ]
    writeFileSync(file, JSON.stringify(policy))
    assert.deepEqual(ciPins(scratch.root, 'circleci'), [
      {
        issuer: `https://oidc.circleci.com/org/${org}`,
        subjectUri: 'https://circleci.com/api/v2/projects/proj-1/pipeline-definitions/def-1',
        claims: {},
      },
    ])
    assert.deepEqual(ciPins(scratch.root, 'buildkite'), [
      {
        issuer: 'https://agent.buildkite.com',
        subjectUri: 'https://buildkite.com/acme/shop',
        claims: {},
      },
    ])
  } finally {
    scratch.drop()
  }
})
