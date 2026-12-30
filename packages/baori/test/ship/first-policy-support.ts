import { generateKeyPairSync, randomBytes, sign } from 'node:crypto'
import { mkdirSync, mkdtempSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'

import { dsseBundleOf, signEnvelopeWith } from '@baori/contract/signing'
import { buildPolicy, keyIdOf } from '@baori/signer'

import { checkedRuntime, readShippedPin } from '../../src/deploy/runtime-pin.js'
import type { RunDeploy } from '../../src/cli/deploy/deploy-command.js'
import type { FirstPolicySeams } from '../../src/cli/deploy/first-policy.js'
import type { PolicySigner } from '../../src/cli/key/policy-signer.js'
import { keep, type Kept } from '../cli-support.js'

const pair = generateKeyPairSync('ec', { namedCurve: 'prime256v1' })
const spki = pair.publicKey.export({ type: 'spki', format: 'der' })

/** The key id of the fake presence key, as Baori derives it from the public key. */
export const presenceKeyId = keyIdOf(spki)

/** What the fake presence helper and the fake runtime saw. */
export interface Seen {
  readonly signs: { count: number }
  readonly puts: { url: string; type: string | null; body: Buffer }[]
  readonly go: (readonly string[])[]
}

export const seen = (): Seen => ({ signs: { count: 0 }, puts: [], go: [] })

/** A presence helper stand-in: signs with a made-up P-256 key, counts the touches, asks nobody. */
export function fakePresence(saw: Seen): Required<FirstPolicySeams> {
  return {
    presence: (key) => {
      const signer: PolicySigner = {
        store: 'hardware-key',
        keyid: key.keyid,
        scheme: 'ecdsa-p256-sha256',
        presence: true,
        sign: (pae) => {
          // eslint-disable-next-line no-param-reassign -- the fake counts its signatures on the shared record
          saw.signs.count += 1
          return Promise.resolve(
            new Uint8Array(sign('sha256', pae, { key: pair.privateKey, dsaEncoding: 'der' })),
          )
        },
      }
      return Promise.resolve(signer)
    },
    clock: () => new Date('2026-11-27T10:00:00Z'),
    random: (size) => new Uint8Array(size).fill(7),
  }
}

/** A project folder, its presence public key file, and what it printed. */
export interface Project {
  readonly root: string
  readonly keyFile: string
  readonly io: Kept
  readonly drop: () => void
}

export function project(): Project {
  const root = mkdtempSync(join(tmpdir(), 'first-policy-'))
  const keyFile = join(root, 'presence.pub')
  writeFileSync(keyFile, pair.publicKey.export({ type: 'spki', format: 'pem' }))
  return {
    root,
    keyFile,
    io: keep(root),
    drop: () => {
      rmSync(root, { recursive: true, force: true })
    },
  }
}

/** A runtime that answers every first policy with the given status, or does not answer at all. */
export function runtime(saw: Seen, status: number | 'down', body = ''): typeof fetch {
  return (url, init) => {
    if (status === 'down') return Promise.reject(new Error('connection refused'))
    const sent = Buffer.from(init?.body as Uint8Array)
    saw.puts.push({
      url: typeof url === 'string' ? url : (url as URL).href,
      type: new Headers(init?.headers).get('content-type'),
      body: sent,
    })
    return Promise.resolve(new Response(body, { status }))
  }
}

/** Wraps a fake Go runner so it answers --print-pin with the runtime the shipped pin names and leaves every other call to it. */
export const withPin =
  (runner: RunDeploy): RunDeploy =>
  (args) =>
    args.includes('--print-pin')
      ? Promise.resolve({
          stdout: `${JSON.stringify({ ok: true, pin: checkedRuntime(readShippedPin()) })}\n`,
          stderr: '',
          code: 0,
        })
      : runner(args)

/** A Go deploy that succeeds, and records the arguments it was given. */
export const goRuns =
  (saw: Seen, line = '{"ok":true,"step":"deploy","digest":"sha256:aa"}'): RunDeploy =>
  (args) => {
    if (args.includes('--print-pin')) {
      const pin = checkedRuntime(readShippedPin())
      return Promise.resolve({
        stdout: `${JSON.stringify({ ok: true, pin })}\n`,
        stderr: '',
        code: 0,
      })
    }
    saw.go.push(args)
    return Promise.resolve({ stdout: `${line}\n`, stderr: '', code: 0 })
  }

/** Random bytes for a test that needs distinct runs. */
export const some = (): string => randomBytes(4).toString('hex')

/** Writes a first policy this laptop already holds, so a deploy resumes it and asks nobody to confirm. */
export async function seedPolicy(root: string): Promise<void> {
  const saw = seen()
  const seams = fakePresence(saw)
  const key = { keyid: presenceKeyId, publicKey: spki.toString('base64') }
  const signer = await seams.presence(key, {
    root,
    id: 'P-01M8A2B3C4D5E6F7G8H9J0K1M2',
  })
  const issuedAt = new Date('2026-11-27T10:00:00Z')
  const { policy } = buildPolicy({
    project: 'P-01M8A2B3C4D5E6F7G8H9J0K1M2',
    environments: [{ name: 'test', reach: { people: [], domains: [], systems: [] } }],
    keys: [
      {
        keyId: key.keyid,
        publicKey: key.publicKey,
        scopes: ['test', 'strict'],
        store: 'hardware-key',
      },
    ],
    issuedAt,
    expiresAt: new Date('2027-11-27T10:00:00Z'),
  })
  const payload = Buffer.from(JSON.stringify(policy))
  const envelope = await signEnvelopeWith('application/vnd.baori.trust-policy.v1+json', payload, [
    signer,
  ])
  mkdirSync(join(root, '.baori/trust'), { recursive: true })
  writeFileSync(join(root, '.baori/trust/trust-policy.json'), payload)
  writeFileSync(
    join(root, '.baori/trust/trust-policy.sigstore.json'),
    dsseBundleOf(envelope, signer.keyid),
  )
}
