/** The helpers of test/unlock-egret-e2e.test.ts: the project, the stand-in Egret, the relay and the waits. */
import type { ChildProcess } from 'node:child_process'
import { mkdirSync, mkdtempSync, writeFileSync } from 'node:fs'
import http from 'node:http'
import type https from 'node:https'
import type { AddressInfo } from 'node:net'
import { dirname, join } from 'node:path'
import { fileURLToPath } from 'node:url'

import {
  digestOf,
  dsseBundleOf,
  signEnvelopeWith,
  type PayloadType,
  type Signer,
} from '@baori/contract/signing'

import { testKeySigner } from '@baori/signer'
import { commitAll, contractJson } from './unlock-egret-git.js'
import { pinned, projectFiles } from './unlock-egret-project.js'

const repo = join(dirname(fileURLToPath(import.meta.url)), '..')
const day = 24 * 60 * 60 * 1000
const at = (when: number): string => new Date(when).toISOString().replace(/\.\d{3}Z$/u, 'Z')
const policyType = 'application/vnd.baori.trust-policy.v1+json' as PayloadType

/** Projects sit beside the package source, so an agent imports the framework by a relative path. */
const fixtures = join(repo, 'packages/baori/test/__fixtures__')
/** The project the CLI runs in: its trust policy lists the laptop's own test key, which signed it. */
export interface Project {
  readonly root: string
  readonly policy: string
  readonly signer: Signer
}

/** A committed project whose first policy lists the test key the CLI makes under the config folder given. */
export async function projectFor(dir: string, config: string): Promise<Project> {
  const root = mkdtempSync(join(fixtures, 'tmp-unlock-egret-'))
  for (const [path, text] of Object.entries(projectFiles)) {
    mkdirSync(dirname(join(root, path)), { recursive: true })
    writeFileSync(join(root, path), text)
  }
  const laptop = {
    home: dir,
    env: (name: string) => (name === 'XDG_CONFIG_HOME' ? config : undefined),
    platform: process.platform,
  }
  const signer = await testKeySigner({ root, id: pinned.id }, laptop)
  const first = contractJson('conformance/trust-policy/pass/first-policy.json') as {
    keys: Record<string, unknown>[]
  }
  const key = {
    ...first.keys[0],
    key_id: signer.keyid,
    public_key: signer.publicKey,
    scope: ['test', 'strict'],
  }
  const policy = {
    ...first,
    project: pinned.id,
    created_at: at(Date.now() - day),
    expires_at: at(Date.now() + 90 * day),
    keys: [{ ...key, added_at: at(Date.now() - day) }],
  }
  const bytes = Buffer.from(`${JSON.stringify(policy, null, 2)}\n`)
  mkdirSync(join(root, '.baori/trust'), { recursive: true })
  writeFileSync(join(root, '.baori/trust/trust-policy.json'), bytes)
  const envelope = await signEnvelopeWith(policyType, bytes, [signer])
  writeFileSync(
    join(root, '.baori/trust/trust-policy.sigstore.json'),
    dsseBundleOf(envelope, signer.keyid),
  )
  commitAll(root)
  return { root, policy: digestOf(bytes), signer }
}

/** One reply the relay passed back from the connector. */
export interface Passed {
  readonly method: string
  readonly path: string
  readonly status: number
  readonly headers: http.IncomingHttpHeaders
  readonly body: string
}

export const listening = async (server: http.Server | https.Server): Promise<number> => {
  await new Promise<void>((done) => server.listen(0, '127.0.0.1', done))
  return (server.address() as AddressInfo).port
}

/** A free loopback port: taken and let go, so the connector can listen on it. */
export async function freePort(): Promise<number> {
  const probe = http.createServer()
  const port = await listening(probe)
  await new Promise<void>((done) =>
    probe.close(() => {
      done()
    }),
  )
  return port
}

/** Keeps one answer of the connector and passes it back to the caller. */
function passBack(
  request: http.IncomingMessage,
  response: http.ServerResponse,
  passed: Passed[],
): (answer: http.IncomingMessage) => void {
  return (answer) => {
    const chunks: Buffer[] = []
    answer.on('data', (chunk: Buffer) => chunks.push(chunk))
    answer.on('end', () => {
      const body = Buffer.concat(chunks)
      const status = answer.statusCode ?? 0
      const { method = '', url: path = '' } = request
      passed.push({ method, path, status, headers: answer.headers, body: body.toString('utf8') })
      response.writeHead(status, answer.headers).end(body)
    })
  }
}

export function recordingRelay(target: number, passed: Passed[]): http.Server {
  return http.createServer((request, response) => {
    const { method, url: path, headers } = request
    const at = { host: '127.0.0.1', port: target, method, path, headers }
    const outgoing = http.request(at, passBack(request, response, passed))
    outgoing.on('error', () => response.writeHead(502).end())
    request.pipe(outgoing)
  })
}

/** Waits until the connector prints its server fingerprint and its public address answers. */
export async function ready(
  connector: ChildProcess,
  logs: string[],
  port: number,
): Promise<string> {
  const deadline = Date.now() + 30_000
  while (Date.now() < deadline) {
    const printed = /server fingerprint ((?:[0-9a-f]{4} ?){16})/u.exec(logs.join(''))
    const answered = await fetch(
      `http://127.0.0.1:${String(port)}/_baori/v1/environments/staging/fix-it`,
    )
      .then((reply) => reply.status)
      .catch(() => 0)
    if (printed?.[1] !== undefined && answered === 200) return printed[1].replaceAll(' ', '')
    if (connector.exitCode !== null) break
    await new Promise((done) => setTimeout(done, 100))
  }
  throw new Error(`the connector did not come up:\n${logs.join('')}`)
}
