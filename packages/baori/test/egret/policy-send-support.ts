import assert from 'node:assert/strict'
import { createServer, type IncomingMessage, type Server } from 'node:http'
import type { AddressInfo } from 'node:net'
import { generateKeyPairSync } from 'node:crypto'
import { mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs'
import { createRequire } from 'node:module'
import { tmpdir } from 'node:os'
import { join } from 'node:path'

import {
  digestOf,
  dsseBundleOf,
  keySigner,
  signEnvelopeWith,
  type PayloadType,
  type Signer,
} from '@baori/contract/signing'

/** A made-up project: the first policy of the contract kit listing one throwaway key. */
export interface Scratch {
  readonly root: string
  readonly policy: string
  readonly key: { readonly signer: Signer; readonly publicDer: string }
  readonly drop: () => void
}

export function scratchProject(): Scratch {
  const root = mkdtempSync(join(tmpdir(), 'baori-policy-send-'))
  const pair = generateKeyPairSync('ec', { namedCurve: 'prime256v1' })
  const der = pair.publicKey.export({ type: 'spki', format: 'der' })
  const keyid = digestOf(der)
  const signer = keySigner({ keyid, scheme: 'ecdsa-p256-sha256', privateKey: pair.privateKey })
  const kit = createRequire(import.meta.url).resolve(
    '@baori/contract/conformance/trust-policy/pass/first-policy.json',
  )
  const first = JSON.parse(readFileSync(kit, 'utf8')) as { keys: Record<string, unknown>[] }
  const entry = { ...first.keys[0], key_id: keyid, algorithm: 'ecdsa-p256-sha256' }
  const keys = [{ ...entry, public_key: der.toString('base64'), scope: ['test', 'strict'] }]
  const bytes = Buffer.from(`${JSON.stringify({ ...first, keys }, null, 2)}\n`)
  mkdirSync(join(root, '.baori/trust'), { recursive: true })
  writeFileSync(join(root, '.baori/trust/trust-policy.json'), bytes)
  return {
    root,
    policy: digestOf(bytes),
    key: { signer, publicDer: der.toString('base64') },
    drop: () => {
      rmSync(root, { recursive: true, force: true })
    },
  }
}

export const policyType = 'application/vnd.baori.trust-policy.v1+json'
export const bundlePath = '.baori/trust/trust-policy.sigstore.json'

/** Signs the project's policy file into the bundle beside it, as the signing step does. */
export async function bundleOf(
  scratch: Scratch,
  type: PayloadType = policyType,
  bytes?: Buffer,
): Promise<Buffer> {
  const payload = bytes ?? readFileSync(join(scratch.root, '.baori/trust/trust-policy.json'))
  const envelope = await signEnvelopeWith(type, payload, [scratch.key.signer])
  const bundle = Buffer.from(dsseBundleOf(envelope, scratch.key.signer.keyid))
  writeFileSync(join(scratch.root, bundlePath), bundle)
  return bundle
}

interface Seen {
  method?: string | undefined
  url?: string | undefined
  type?: string | undefined
  body: Buffer
}

/** A loopback runtime that records every request and answers with the next reply. */
export async function runtime(replies: [number, string, Record<string, string>?][]): Promise<{
  address: string
  seen: Seen[]
  connections: number
  close: () => Promise<void>
}> {
  const seen: Seen[] = []
  const state = { connections: 0 }
  const server: Server = createServer((request: IncomingMessage, response) => {
    const chunks: Buffer[] = []
    request.on('data', (chunk: Buffer) => chunks.push(chunk))
    request.on('end', () => {
      const { method, url, headers: sent } = request
      seen.push({ method, url, type: sent['content-type'], body: Buffer.concat(chunks) })
      const [status, text, headers] = replies[Math.min(seen.length, replies.length) - 1] ?? [
        500,
        '',
      ]
      response.writeHead(status, { 'content-type': 'application/json', ...headers }).end(text)
    })
  })
  server.on('connection', () => (state.connections += 1))
  await new Promise<void>((done) => server.listen(0, '127.0.0.1', done))
  const { port } = server.address() as AddressInfo
  return {
    address: `http://127.0.0.1:${String(port)}`,
    seen,
    get connections() {
      return state.connections
    },
    close: () =>
      new Promise<void>((done) =>
        server.close(() => {
          done()
        }),
      ),
  }
}

export const noCi = {}
export const code =
  (what: string, pattern?: RegExp) =>
  (error: unknown): boolean => {
    assert.equal((error as { code?: string }).code, what)
    if (pattern !== undefined) assert.match((error as Error).message, pattern)
    return true
  }
