import { generateKeyPairSync, sign, verify } from 'node:crypto'
import { mkdirSync, writeFileSync } from 'node:fs'
import { join } from 'node:path'

import type { RunDeploy } from '../../src/cli/deploy/deploy-command.js'
import { main, type CliSeams } from '../../src/cli/main.js'
import { payloadOf, signatureOf } from '../../src/cli/ship/simple-signing.js'
import { copyOf, keep, type Kept } from '../cli-support.js'

export const digest = `sha256:${'ab'.repeat(32)}`
export const customerSecret = 'customer-credential-never-printed'

export const mine = generateKeyPairSync('ec', { namedCurve: 'prime256v1' })
export const theirs = generateKeyPairSync('ec', { namedCurve: 'prime256v1' })

/** A cosign sign-blob bundle, in the older form, signed by one of the two keys. */
export const bundleOf = (blob: string, other = false): string =>
  JSON.stringify({
    base64Signature: sign(
      'sha256',
      Buffer.from(blob),
      other ? theirs.privateKey : mine.privateKey,
    ).toString('base64'),
  })

/** The cosign seams over node's crypto: the key path picks the key; only trusted.pub verifies. */
export function cosignSeams(): Required<Pick<CliSeams, 'signImage' | 'verifyImage'>> {
  return {
    signImage: ({ digest: blob, keyPath }) =>
      Promise.resolve(bundleOf(blob, keyPath.includes('other'))),
    verifyImage: ({ digest: blob, keyPath, signature }) =>
      Promise.resolve(
        keyPath.endsWith('trusted.pub') &&
          verify(
            'sha256',
            Buffer.from(blob),
            mine.publicKey,
            Buffer.from(signatureOf(signature), 'base64'),
          ),
      ),
  }
}

/** A copy of the cli-shop project and the key paths the cosign seams read. */
export interface Shop {
  readonly root: string
  readonly signing: string
  readonly trusted: string
}

export async function inShop(body: (shop: Shop) => Promise<void>): Promise<void> {
  const copy = copyOf('cli-shop')
  try {
    await body({
      root: copy.root,
      signing: join(copy.root, 'mine.key'),
      trusted: join(copy.root, 'trusted.pub'),
    })
  } finally {
    copy.drop()
  }
}

/** What reached the Go command. */
export interface Sent {
  readonly deploys: (readonly string[])[]
}

export const fresh = (): Sent => ({ deploys: [] })

export const goAnswers =
  (sent: Sent, line: string, code = 0): RunDeploy =>
  (args) => {
    sent.deploys.push(args)
    return Promise.resolve({ stdout: `${line}\n`, stderr: '', code })
  }

export function seamsOf(sent: Sent, more: Partial<CliSeams> = {}): CliSeams {
  const env: Partial<Record<string, string>> = { CUSTOMER_TOKEN: customerSecret }
  return {
    buildGuard: () => Promise.reject(new Error('the guard build was not expected')),
    buildImage: (request) => Promise.resolve({ tag: request.tag, digest, bytes: 1024 }),
    runDeploy: goAnswers(sent, JSON.stringify({ ok: true, step: 'deploy', digest })),
    env: (name) => env[name],
    ...cosignSeams(),
    ...more,
  }
}

export const printed = (io: Kept): string => [...io.lines, ...io.errors].join('\n')

/** One run of main in the shop, giving what it printed and its exit code. */
export interface Ran {
  readonly io: Kept
  readonly code: number
}

export async function runIn(shop: Shop, args: readonly string[], seams: CliSeams): Promise<Ran> {
  const io = keep(shop.root)
  const code = await main(args, io, seams)
  return { io, code }
}

/** Keeps a signed simple-signing payload of the image where deploy reads it, signed by mine. */
export function keepSigned(shop: Shop): void {
  const folder = join(shop.root, '.baori/ship')
  const payload = payloadOf('registry.test/shop', digest)
  mkdirSync(folder, { recursive: true })
  writeFileSync(join(folder, 'payload.json'), payload)
  writeFileSync(join(folder, 'signature.bundle'), bundleOf(payload))
}

/** baori deploy of the kept signed image, checked against key. */
export function deployArgs(shop: Shop, key = shop.trusted): string[] {
  return [
    'deploy',
    '--target',
    'server',
    '--image',
    `registry.test/shop@${digest}`,
    '--payload',
    join(shop.root, '.baori/ship/payload.json'),
    '--signature',
    join(shop.root, '.baori/ship/signature.bundle'),
    '--key',
    key,
    '--company',
    'shop',
    '--credentials',
    'CUSTOMER_TOKEN',
  ]
}
