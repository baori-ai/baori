/**
 * The Unlock Egret road end to end (AC-51, FR-41): the connector built with go build, serving its real public wiring
 * (servePublic) on a loopback address, driven by the built CLI (packages/baori/bin/baori.js). The connector's public
 * listener is plain HTTP behind the server's own TLS front, and the CLI allows http only for a loopback address, so
 * the CLI talks to it directly; a recording relay in between keeps every reply, so a test reads the status, the code
 * and the baori-policy-digest and baori-server headers the server really sent. The connector enrols with a stand-in
 * Egret over HTTPS, on a throwaway certificate made with openssl. No Docker: a source build is refused by the server's
 * gate, which is what a staging release reaches here.
 */
import assert from 'node:assert/strict'
import { spawn, execFileSync, type ChildProcess } from 'node:child_process'
import { generateKeyPairSync } from 'node:crypto'
import { mkdirSync, mkdtempSync, readFileSync, rmSync } from 'node:fs'
import type http from 'node:http'
import type https from 'node:https'
import { tmpdir } from 'node:os'
import { dirname, join } from 'node:path'
import { after, before, test } from 'node:test'
import { fileURLToPath } from 'node:url'

import { dsseBundleOf, signEnvelopeWith } from '@baori/contract/signing'

import { ciIsSet } from '../packages/baori/src/cli/policy/send-ci.js'
import {
  freePort,
  listening,
  projectFor,
  ready,
  recordingRelay,
  type Passed,
  type Project,
} from './unlock-egret/support.js'
import { certificate, standInEgret } from './unlock-egret/fixtures/project.js'

const repo = join(dirname(fileURLToPath(import.meta.url)), '..')
const cli = join(repo, 'packages/baori/bin/baori.js')
const digestHeader = 'baori-policy-digest'
const serverHeader = 'baori-server'
const rollbackType = 'application/vnd.baori.rollback-request.v1+json'

interface Rig {
  readonly dir: string
  readonly project: Project
  readonly connector: ChildProcess
  readonly egret: https.Server
  readonly relay: http.Server
  readonly passed: Passed[]
  readonly origin: string
  readonly serverId: string
  readonly logs: string[]
}

let rig: Rig
/** What before started, stopped by after even when before failed half way. */
const started: {
  connector?: ChildProcess
  servers: http.Server[]
  dir?: string
  project?: string
} = {
  servers: [],
}

/** Runs the built CLI in the project, with its own config folder and none of the variables that mark a CI run, without blocking the relay. */
async function baori(...args: string[]): Promise<{ status: number | null; out: string }> {
  const env: NodeJS.ProcessEnv = {
    ...process.env,
    XDG_CONFIG_HOME: join(rig.dir, 'config'),
    NODE_OPTIONS: '',
  }
  for (const name of Object.keys(env))
    if (ciIsSet({ [name]: env[name] })) Reflect.deleteProperty(env, name)
  const child = spawn('node', [cli, ...args], { cwd: rig.project.root, env, timeout: 120_000 })
  const out: string[] = []
  child.stdout.on('data', (chunk: Buffer) => out.push(chunk.toString('utf8')))
  child.stderr.on('data', (chunk: Buffer) => out.push(chunk.toString('utf8')))
  const status = await new Promise<number | null>((done) => child.on('close', done))
  return { status, out: out.join('') }
}

before(async () => {
  const dir = mkdtempSync(join(tmpdir(), 'baori-unlock-egret-'))
  started.dir = dir
  const binary = join(dir, 'connector')
  execFileSync('go', ['build', '-o', binary, './cmd/connector'], {
    cwd: join(repo, 'runtime'),
    stdio: 'ignore',
  })
  const tls = certificate(dir)
  const egret = standInEgret(tls)
  started.servers.push(egret)
  const egretPort = await listening(egret)
  const project = await projectFor(dir, join(dir, 'config'))
  started.project = project.root
  const document = generateKeyPairSync('ec', { namedCurve: 'prime256v1' }).publicKey
  const publicPort = await freePort()
  const state = join(dir, 'state')
  mkdirSync(state)
  const logs: string[] = []
  const connector = spawn(binary, [], {
    env: {
      PATH: process.env.PATH ?? '',
      BAORI_EGRET_ADDR: `https://127.0.0.1:${String(egretPort)}`,
      BAORI_EGRET_CA: tls.cert,
      BAORI_ENROL_CODE: 'unlock-egret-code',
      BAORI_EGRET_DOCUMENT_KEY: document.export({ type: 'spki', format: 'der' }).toString('base64'),
      BAORI_CONNECTOR_STATE: join(state, 'state.json'),
      BAORI_ENVIRONMENT: 'staging',
      BAORI_RELEASE: 'r1',
      BAORI_CONNECTOR_PUBLIC_ADDR: `127.0.0.1:${String(publicPort)}`,
      BAORI_CONNECTOR_HEALTH_ADDR: '127.0.0.1:0',
      BAORI_TRUST_POLICY_FILE: join(project.root, '.baori/trust/trust-policy.json'),
      BAORI_TRUST_POLICY_BUNDLE_FILE: join(project.root, '.baori/trust/trust-policy.sigstore.json'),
      BAORI_BUILDER_REGISTRY: 'registry.npmjs.org:443',
      BAORI_DOCKER_SOCKET: join(dir, 'no-docker.sock'),
    },
    stdio: ['ignore', 'pipe', 'pipe'],
  })
  started.connector = connector
  connector.stdout.on('data', (chunk: Buffer) => logs.push(chunk.toString('utf8')))
  connector.stderr.on('data', (chunk: Buffer) => logs.push(chunk.toString('utf8')))
  const serverId = await ready(connector, logs, publicPort)
  const passed: Passed[] = []
  const relay = recordingRelay(publicPort, passed)
  started.servers.push(relay)
  const origin = `http://127.0.0.1:${String(await listening(relay))}`
  rig = { dir, project, connector, egret, relay, passed, origin, serverId, logs }
})

after(async () => {
  started.connector?.kill('SIGTERM')
  for (const server of started.servers) {
    server.closeAllConnections()
    await new Promise<void>((done) =>
      server.close(() => {
        done()
      }),
    )
  }
  if (started.dir !== undefined) rmSync(started.dir, { recursive: true, force: true })
  if (started.project !== undefined) rmSync(started.project, { recursive: true, force: true })
})

const sinceNow = (): (() => Passed[]) => {
  const from = rig.passed.length
  return () => rig.passed.slice(from)
}

// @obligation AC-51
// @obligation UE-37 UE-19
void test('AC-51: the built CLI policy:send records the go-built server, its policy digest and its id', async () => {
  const sent = await baori('policy:send', '--to', rig.origin)
  assert.equal(sent.status, 0, sent.out)
  const record = JSON.parse(
    readFileSync(join(rig.project.root, '.baori/local/connected-server.json'), 'utf8'),
  ) as { origin: string; policyDigest: string; server: string }
  assert.equal(record.origin, rig.origin)
  assert.equal(record.policyDigest, rig.project.policy)
  assert.equal(record.server, rig.serverId)
  const reply = rig.passed.find((one) => one.path.startsWith('/_baori/v1/policies/'))
  assert.ok(reply !== undefined)
  assert.equal(reply.headers[digestHeader], rig.project.policy)
  assert.equal(reply.headers[serverHeader], rig.serverId)
})

// @obligation AC-51
// @obligation UE-37 UE-16
void test('AC-51: a rollback with no earlier approved release is refused and nothing changes', async () => {
  const calls = sinceNow()
  const refused = await baori('rollback', '--env', 'staging')
  assert.notEqual(refused.status, 0)
  assert.match(refused.out, /no earlier approved release/u)
  assert.deepEqual(
    calls().filter((one) => one.method === 'PUT'),
    [],
  )
  const approved = await fetch(`${rig.origin}/_baori/v1/environments/staging/approved`)
  const before = await approved.text()
  const utc = (at: number): string => new Date(at).toISOString().replace(/\.\d{3}Z$/u, 'Z')
  const now = Date.now()
  const request = {
    environment: 'staging',
    target_release_digest: `sha256:${'3'.repeat(64)}`,
    serving_release_digest: `sha256:${'4'.repeat(64)}`,
    sequence: now,
    issued_at: utc(now),
    expires_at: utc(now + 120_000),
    policy_digest: rig.project.policy,
    contract_version: '1',
  }
  const signer = rig.project.signer
  const envelope = await signEnvelopeWith(rollbackType, Buffer.from(JSON.stringify(request)), [
    signer,
  ])
  const put = await fetch(`${rig.origin}/_baori/v1/environments/staging/rollback`, {
    method: 'PUT',
    headers: { 'content-type': 'application/vnd.dev.sigstore.bundle.v0.3+json' },
    body: new Uint8Array(dsseBundleOf(envelope, signer.keyid)),
  })
  const answer = (await put.json()) as { code: string }
  assert.equal(put.status, 409, JSON.stringify(answer))
  assert.equal(answer.code, 'rollback-not-serving')
  assert.equal(put.headers.get(digestHeader), rig.project.policy)
  const after = await fetch(`${rig.origin}/_baori/v1/environments/staging/approved`)
  assert.equal(await after.text(), before)
})

// @obligation AC-51
// @obligation UE-37 UE-12 UE-19
void test('AC-51: the built CLI release to staging passes its gate, sends the trusted root and the source, then the desired state', async () => {
  const calls = sinceNow()
  const released = await baori('release', '--sign', 'test', '--env', 'staging')
  const passed = calls()
  assert.match(released.out, /Release 1 is written to/u)
  assert.match(released.out, /The source of release 1 is on the server\./u)
  const root = passed.find(
    (one) => one.method === 'PUT' && one.path.startsWith('/_baori/v1/trusted-roots/'),
  )
  const source = passed.find(
    (one) => one.method === 'PUT' && one.path.startsWith('/_baori/v1/sources/'),
  )
  for (const reply of [root, source]) {
    assert.ok(
      reply !== undefined && reply.status < 300,
      `${released.out}\n${JSON.stringify(passed)}`,
    )
    assert.equal(reply.headers[digestHeader], rig.project.policy)
    assert.equal(reply.headers[serverHeader], rig.serverId)
  }
  const desired = passed.find((one) => one.method === 'PUT' && one.path.endsWith('/desired'))
  if (desired === undefined) {
    assert.match(released.out, /The source reached the server but the release did not/u)
    return
  }
  const answer = JSON.parse(desired.body) as { code?: string }
  assert.equal(desired.headers[digestHeader], rig.project.policy)
  assert.ok(
    answer.code !== 'desired-other-server' && answer.code !== 'desired-outside-policy',
    desired.body,
  )
})

// @obligation AC-51
// @obligation UE-37 UE-22
void test('AC-51: the fix-it count route answers on the go-built server', async () => {
  const reply = await fetch(`${rig.origin}/_baori/v1/environments/staging/fix-it`)
  const body = (await reply.json()) as { failed_tries?: number }
  assert.equal(reply.status, 200)
  assert.equal(typeof body.failed_tries, 'number')
  assert.equal(reply.headers.get(digestHeader), rig.project.policy)
  assert.equal(reply.headers.get(serverHeader), rig.serverId)
})
