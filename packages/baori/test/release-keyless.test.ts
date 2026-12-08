import assert from 'node:assert/strict'
import { createPublicKey } from 'node:crypto'
import { existsSync, readFileSync, writeFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

import {
  loadTrustedRoot,
  verifyEnvelope,
  verifyKeyless,
  type PayloadType,
} from '@baori/contract/signing'

import { releaseCommand } from '../src/cli/release/release-command.js'
import { desiredSignerOf } from '../src/release/ci/ci-signers.js'
import { roadClientFor } from '../src/road/client.js'
import { writeServerRecord } from '../src/road/record.js'
import type { RoadClientFor } from '../src/seams/road.js'
import { keep } from './cli-support.js'
import { commandSeams, shopProject, type Scratch } from './release/release-projects.js'
import {
  der,
  fakeSigstore,
  jwt,
  pkcs8,
  recorded,
  type FakeOptions,
} from './release/keyless-fakes.js'
import { fixedClock, testKey, withReleaseLocks } from './release/release-support.js'
import { fakeNetwork, origin, type Logged } from './road/road-support.js'

const githubEnv: Record<string, string> = {
  GITHUB_ACTIONS: 'true',
  ACTIONS_ID_TOKEN_REQUEST_URL: 'https://token.actions.fake.test/token?api-version=2.0',
  ACTIONS_ID_TOKEN_REQUEST_TOKEN: 'request-token',
}
const gitlabEnv = { GITLAB_CI: 'true', SIGSTORE_ID_TOKEN: jwt({ sub: 'p', aud: ['sigstore'] }) }
const workflow = 'acme/refund-helper/.github/workflows/release.yml@refs/heads/main'
const pipeline = 'gitlab.com/acme/refund-helper//.gitlab-ci.yml@refs/heads/main'
const github = {
  issuer: 'https://token.actions.githubusercontent.com',
  subjectUri: `https://github.com/${workflow}`,
  claims: { '1.3.6.1.4.1.57264.1.15': '495574555', '1.3.6.1.4.1.57264.1.17': '71096353' },
}

/** Pins the GitHub workflow and the GitLab pipeline in the scratch project's trust policy. */
function pinCi(scratch: Scratch): void {
  const file = join(scratch.root, '.baori/trust/trust-policy.json')
  const policy = JSON.parse(readFileSync(file, 'utf8')) as Record<string, unknown>
  const at = { signing: 'keyless', scope: ['test'], label: 'ci', added_at: '2026-11-01T00:00:00Z' }
  const ids = (repository_id: string, repository_owner_id: string, job_workflow_ref: string) => ({
    repository_id,
    repository_owner_id,
    job_workflow_ref,
  })
  const gitlab = { project_id: '4242', namespace_id: '77', ci_config_ref_uri: pipeline }
  const ci_identities = [
    {
      ...at,
      provider: 'github',
      issuer: github.issuer,
      claims: ids('495574555', '71096353', workflow),
    },
    { ...at, provider: 'gitlab', issuer: 'https://gitlab.com', claims: gitlab },
  ]
  writeFileSync(file, JSON.stringify({ ...policy, ci_identities }))
}

const root = () => {
  const loaded = loadTrustedRoot(der(recorded.root))
  assert.ok(loaded.ok)
  return loaded.root
}

/** A connected server that approves nothing yet and accepts every put, with the log of what reached it. */
async function connectServer(scratch: Scratch): Promise<{ road: RoadClientFor; log: Logged[] }> {
  await writeServerRecord(scratch.root, {
    origin,
    policyDigest: scratch.policy,
    recordedAt: '2026-11-26T09:00:00.000Z',
    server: '5e'.repeat(32),
  })
  const network = fakeNetwork((request) =>
    request.method === 'GET' ? { status: 200, body: [] } : { status: 201 },
  )
  return { road: (server) => roadClientFor(server, network.fetch), log: network.log }
}

/**
 * Runs baori release --ci over a shop project with the fake Sigstore; gives the exit code, the line, the project, how
 * often the stored test key signer was asked and, when connected, what reached the server.
 */
async function ciRelease(
  options: FakeOptions,
  env: Record<string, string> = githubEnv,
  connected = false,
) {
  const scratch = shopProject(testKey('ec'))
  pinCi(scratch)
  const fake = fakeSigstore(options)
  const io = keep(scratch.root)
  const net = { fetch: fake.fetch, now: () => 0, sleep: () => Promise.resolve() }
  const flags = { target: 'source', sign: 'test', environment: 'staging', ci: true } as const
  const seams = commandSeams(scratch)
  const testSigner = { calls: 0 }
  const server = connected ? await connectServer(scratch) : undefined
  const code = await releaseCommand(flags, io, {
    ...seams,
    release: {
      ...seams.release,
      signer: (scope, project) => {
        testSigner.calls += 1
        return seams.release.signer(scope, project)
      },
    },
    env: withReleaseLocks((name) => env[name]),
    fetch: fake.fetch,
    keyless: { net, key: pkcs8(recorded.fakeSignerPkcs8), shippedRoot: root },
    ...(server === undefined ? {} : { road: server.road }),
  })
  assert.equal(io.lines.length, 1)
  const line = JSON.parse(io.lines[0] ?? '') as Record<string, unknown>
  return { code, line, scratch, calls: fake.calls, testSigner, road: server?.log ?? [] }
}

const releaseType = 'application/vnd.baori.release.v1+json' as PayloadType
const shipped = (scratch: Scratch, file: string): Buffer =>
  readFileSync(join(scratch.root, '.baori/ship/1', file))
const releaseOf = (scratch: Scratch) =>
  JSON.parse(shipped(scratch, 'release.json').toString('utf8')) as {
    source: { repository: string; ci: unknown }
    builder: { kind: string }
  }

// @obligation AC-30
// @obligation AC-42
void test('EF-19 AC-30 AC-42: GitHub keyless signs, the bundle passes verifyKeyless and source.ci is the certificate, not the env', async () => {
  const fakeEnv = { ...githubEnv, GITHUB_REPOSITORY: 'evil/other', GITHUB_RUN_ID: '1' }
  const { code, line, scratch, calls } = await ciRelease({ leaf: 'github' }, fakeEnv)
  try {
    assert.equal(code, 0)
    const { digest } = line
    const identity = github.subjectUri
    const ok = { ok: true, environment: 'staging', release: 1, digest, written: true }
    assert.deepEqual(line, { ...ok, signer: 'keyless', identity })
    const release = releaseOf(scratch)
    const run_url = 'https://github.com/acme/refund-helper/actions/runs/123456789'
    const ci = { provider: 'github', pipeline: 'release.yml', run: '123456789', run_url }
    assert.deepEqual(release.source.ci, ci)
    assert.equal(release.source.repository, 'https://github.com/acme/refund-helper')
    assert.equal(release.builder.kind, 'ci')
    const keyless = { identity: github, trustedRoot: der(recorded.root) }
    const options = { payloadType: releaseType, keyless, now: fixedClock() }
    const verified = await verifyKeyless(shipped(scratch, 'release.sigstore.json'), options)
    assert.ok(verified.ok)
    const first = ['GET token.actions.fake.test/token', 'POST fulcio.fake.test/api/v2/signingCert']
    assert.deepEqual(calls.slice(0, 2), first)
  } finally {
    scratch.drop()
  }
})

// @obligation AC-30
void test('EF-19 AC-30: GitLab keyless signs from SIGSTORE_ID_TOKEN with source.ci from the certificate', async () => {
  const { code, line, scratch } = await ciRelease({ leaf: 'gitlab' }, gitlabEnv)
  try {
    assert.equal(code, 0)
    assert.equal(line.identity, `https://${pipeline}`)
    const run_url = 'https://gitlab.com/acme/refund-helper/-/jobs/987654'
    const ci = { provider: 'gitlab', pipeline: '.gitlab-ci.yml', run: '987654', run_url }
    assert.deepEqual(releaseOf(scratch).source.ci, ci)
  } finally {
    scratch.drop()
  }
})

const refusals: [FakeOptions, string][] = [
  [{ leaf: 'wrongIssuer' }, 'identity-mismatch'],
  [{ leaf: 'wrongRepo' }, 'identity-name-only'],
  [{ leaf: 'expired' }, 'wrong-key'],
  [{ leaf: 'github', dropProof: true }, 'no inclusion proof'],
  [{ leaf: 'otherCommit' }, 'names commit 0{40}'],
  [{ leaf: 'github', fulcio: [200] }, 'no certificate with an embedded SCT'],
]

// @obligation AC-31
void test('EF-19 AC-31: a wrong issuer, wrong repository, expired certificate or missing proof is refused and no bundle is kept', async () => {
  for (const [options, says] of refusals) {
    const { code, line, scratch } = await ciRelease(options)
    try {
      assert.equal(code, 1, says)
      assert.equal(line.code, 'release-sign-failed')
      assert.match(String(line.message), new RegExp(says, 'u'))
      assert.equal(existsSync(join(scratch.root, '.baori/ship/1')), false)
    } finally {
      scratch.drop()
    }
  }
})

// @obligation AC-33
void test('EF-19 AC-33: a Rekor upload that times out and answers 409 on retry fetches the existing entry, no fallback', async () => {
  const { code, line, scratch, calls } = await ciRelease({
    leaf: 'github',
    rekor: ['timeout-logged'],
  })
  try {
    assert.equal(code, 0)
    assert.equal(line.signer, 'keyless')
    assert.equal(line.fallback, undefined)
    const posts = calls.filter((one) => one === 'POST rekor.fake.test/api/v1/log/entries')
    assert.equal(posts.length, 2)
    assert.match(
      String(calls.at(-1)),
      /^GET rekor\.fake\.test\/api\/v1\/log\/entries\/[0-9a-f]{64}$/u,
    )
  } finally {
    scratch.drop()
  }
})

const desiredType = 'application/vnd.baori.c9.desired-state.v1+json'
const leafKey = createPublicKey(pkcs8(recorded.fakeSignerPkcs8)).export({
  type: 'spki',
  format: 'pem',
})

/** The desired state the server got: its DSSE envelope, as sent in the upload body. */
const desiredSent = (log: readonly Logged[]): { signatures: { keyid: string }[] } => {
  const upload = log.find((one) => one.method === 'PUT' && one.url.endsWith('/desired'))
  assert.ok(upload !== undefined, 'no desired state reached the server')
  return (JSON.parse(String(upload.body)) as { desired: { signatures: { keyid: string }[] } })
    .desired
}

// @obligation AC-21
// @obligation AC-23
void test('AC-21 AC-23: --ci to a connected server signs the desired state keyless; the test key signer in the seam is never called', async () => {
  const { code, line, scratch, testSigner, road } = await ciRelease(
    { leaf: 'github' },
    githubEnv,
    true,
  )
  try {
    assert.equal(code, 0)
    assert.deepEqual([line.signer, line.status], ['keyless', 201])
    assert.equal(testSigner.calls, 0)
    const desired = desiredSent(road)
    assert.deepEqual(
      desired.signatures.map((one) => one.keyid),
      [github.subjectUri],
    )
    const scheme = 'ecdsa-p256-sha256' as const
    const keys = [{ keyid: github.subjectUri, scheme, publicKeyPem: leafKey }]
    const verified = await verifyEnvelope(JSON.stringify(desired), {
      payloadType: desiredType,
      keys,
    })
    assert.ok(verified.ok)
  } finally {
    scratch.drop()
  }
})

// @obligation AC-21
void test('AC-21: a CI desired state with no keyless signer never takes the seam signer; a laptop release does', () => {
  const seam = () => Promise.reject(new Error('the stored test key'))
  assert.throws(() => desiredSignerOf({ ci: true }, undefined, seam), {
    code: 'ci_identity_missing',
  })
  assert.equal(desiredSignerOf({}, undefined, seam), seam)
})

// @obligation AC-21
void test('AC-21: --ci to a connected server sends the desired state keyless Sigstore bundle beside it', async () => {
  const { scratch, road } = await ciRelease({ leaf: 'github' }, githubEnv, true)
  try {
    const upload = road.find((one) => one.method === 'PUT' && one.url.endsWith('/desired'))
    const body = JSON.parse(String(upload?.body)) as {
      desired: { payload: string }
      desired_bundle: string
    }
    const bundle = Buffer.from(body.desired_bundle, 'base64')
    const keyless = { identity: github, trustedRoot: der(recorded.root) }
    const verified = await verifyKeyless(bundle, {
      payloadType: desiredType,
      keyless,
      now: fixedClock(),
    })
    assert.ok(verified.ok)
    assert.equal(Buffer.from(verified.bytes).toString('base64'), body.desired.payload)
    const record = process.env.BAORI_RECORD_DESIRED_UPLOAD
    if (record !== undefined && record !== '') writeFileSync(record, String(upload?.body))
  } finally {
    scratch.drop()
  }
})
