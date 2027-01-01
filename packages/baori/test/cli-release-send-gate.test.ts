import assert from 'node:assert/strict'
import { createPrivateKey, generateKeyPairSync, sign } from 'node:crypto'
import { existsSync, readFileSync, writeFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'

import { runTool } from '../src/cli/build/image/run-tool.js'
import { payloadWithRuntime } from '../src/cli/deploy/image/aws-steps.js'
import { recordDeploy } from '../src/cli/deploy/release/release-history.js'
import { releaseOver } from '../src/cli/release/release-command.js'
import { releaseFlagsOf } from '../src/cli/release/release-flags.js'
import { writeServerRecord } from '../src/road/record.js'
import { keep } from './cli-support.js'
import { commandSeams, shopProject, type Scratch } from './release/release-projects.js'
import { testKey } from './release/release-support.js'
import { fakeNetwork, origin, type Logged, type Reply } from './road/road-support.js'

const pem = (der: string): string =>
  `-----BEGIN PUBLIC KEY-----\n${(der.match(/.{1,64}/gu) ?? []).join('\n')}\n-----END PUBLIC KEY-----\n`

const staging = { target: 'source', sign: 'test', environment: 'staging' } as const

/** The id of the connected server, as the connector prints its fingerprint. */
const serverId = '5e'.repeat(32)

async function connect(scratch: Scratch): Promise<void> {
  await writeServerRecord(scratch.root, {
    origin,
    policyDigest: scratch.policy,
    recordedAt: '2026-11-26T09:00:00.000Z',
    server: serverId,
  })
}

const accepting = (request: Logged): Reply =>
  request.method === 'GET' ? { status: 200, body: [] } : { status: 201 }

const runtimeFolder = fileURLToPath(new URL('../../../runtime', import.meta.url))
const repository = '123456789012.dkr.ecr.eu-west-1.amazonaws.com/acme/agent'
const imageDigest = `sha256:${'1a'.repeat(32)}`
const toGate = releaseFlagsOf(['--env', 'staging', '--location', 'eu-main'])

/** What baori deploy does last: the image signed with the customer's key and recorded for staging. Gives the public key. */
function keepSignedImage(root: string): string {
  const key = generateKeyPairSync('ec', {
    namedCurve: 'prime256v1',
    publicKeyEncoding: { type: 'spki', format: 'pem' },
    privateKeyEncoding: { type: 'pkcs8', format: 'pem' },
  })
  const runtimeDigest = `sha256:${'2b'.repeat(32)}`
  const payload = payloadWithRuntime({ repository, digest: imageDigest }, runtimeDigest)
  const signed = sign('sha256', Buffer.from(payload), createPrivateKey(key.privateKey))
  recordDeploy({
    root,
    target: 'aws',
    environment: 'staging',
    release: {
      image: `${repository}@${imageDigest}`,
      digest: imageDigest,
      runtimeDigest,
      payload: Buffer.from(payload).toString('base64'),
      signature: signed.toString('base64'),
      publicKey: key.publicKey,
      pinBundle: {
        image: `ghcr.io/baori-ai/runtime@${runtimeDigest}`,
        payload: 'e30=',
        signature: 'e30=',
      },
      at: '2026-11-26T09:00:00.000Z',
    },
  })
  return key.publicKey
}

const stateIn = (body: unknown): Record<string, unknown> => {
  const upload = JSON.parse(String(body)) as { desired: { payload: string } }
  return JSON.parse(Buffer.from(upload.desired.payload, 'base64').toString('utf8')) as Record<
    string,
    unknown
  >
}

// @obligation AC-51
void test('AC-51: the document the real sender makes from the kept signed image passes the real driver image check at the gate', async () => {
  const scratch = shopProject(testKey('ec'))
  try {
    await connect(scratch)
    const imageKey = keepSignedImage(scratch.root)
    const network = fakeNetwork(accepting)
    await releaseOver(toGate, keep(scratch.root), {
      ...commandSeams(scratch),
      fetch: network.fetch,
    })
    const body = String(network.log.at(-1)?.body)
    const release = JSON.parse(
      readFileSync(join(scratch.root, '.baori/ship/1/release.json'), 'utf8'),
    ) as { targets: { image: Record<string, string> }[]; source_build?: unknown }
    assert.equal(release.source_build, undefined)
    assert.deepEqual(release.targets[0]?.image, {
      registry: '123456789012.dkr.ecr.eu-west-1.amazonaws.com',
      repository: 'acme/agent',
      digest: imageDigest,
    })
    const sent = join(scratch.root, 'sent.json')
    const { signer } = scratch.key
    writeFileSync(
      sent,
      JSON.stringify({
        upload: Buffer.from(body).toString('base64'),
        server: serverId,
        now: stateIn(body).issued_at,
        image_key: imageKey,
        signer: { id: signer.keyid, scheme: signer.scheme, pem: pem(scratch.key.publicDer) },
      }),
    )
    const name = 'TestAC51TheUploadTheSenderMadePassesTheRealDriversImageCheck'
    const ran = await runTool('go', {
      args: ['test', '-count=1', '-run', `^${name}$`, '-v', './cmd/connector/'],
      cwd: runtimeFolder,
      env: { BAORI_SENT_UPLOAD: sent },
    })
    assert.ok(ran.stdout.includes(`--- PASS: ${name}`), `${ran.stdout}${ran.stderr}`)
  } finally {
    scratch.drop()
  }
})

// @obligation AC-52
void test('AC-52: a release to a gate with no signed image record sends nothing and says to run baori deploy first', async () => {
  const scratch = shopProject(testKey('ec'))
  try {
    await connect(scratch)
    const network = fakeNetwork(accepting)
    const refused = (sentence: RegExp, code: string): Promise<void> =>
      assert.rejects(
        releaseOver(toGate, keep(scratch.root), { ...commandSeams(scratch), fetch: network.fetch }),
        { code, message: sentence },
      )
    await refused(
      /^No signed image is recorded for staging, so nothing was sent\. Run baori deploy --target aws first, then run baori release again\.$/u,
      'release-gate-no-image',
    )
    keepSignedImage(scratch.root)
    writeFileSync(join(scratch.root, '.baori/releases/aws-staging.json'), '{')
    await refused(/Run baori deploy again/u, 'deploy-step-failed')
    assert.deepEqual(network.log, [])
    assert.equal(existsSync(join(scratch.root, '.baori/ship/1')), false)
  } finally {
    scratch.drop()
  }
})

// @obligation AC-73
void test('AC-73: a release to a gate signs its location and one to a plain server signs none', async () => {
  const scratch = shopProject(testKey('ec'))
  try {
    await connect(scratch)
    keepSignedImage(scratch.root)
    const network = fakeNetwork(accepting)
    const seams = { ...commandSeams(scratch), fetch: network.fetch }
    await releaseOver(toGate, keep(scratch.root), seams)
    const gate = network.log.at(-1)
    assert.equal(gate?.url, `${origin}/_baori/v1/locations/eu-main/environments/staging/desired`)
    assert.equal(stateIn(gate.body).location, 'eu-main')
    await releaseOver(staging, keep(scratch.root), seams)
    const plain = network.log.at(-1)
    assert.equal(plain?.url, `${origin}/_baori/v1/environments/staging/desired`)
    const state = stateIn(plain.body)
    assert.equal('location' in state, false)
    assert.deepEqual(
      [state.registry, state.image_signature, state.image_payload],
      ['source', '', ''],
    )
    assert.throws(() => releaseFlagsOf(['--location', 'Not A Place']), { code: 'bad-flag' })
  } finally {
    scratch.drop()
  }
})
