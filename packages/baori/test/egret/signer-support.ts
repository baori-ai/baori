import { generateKeyPairSync } from 'node:crypto'
import { chmod, mkdir, mkdtemp, readdir, writeFile } from 'node:fs/promises'
import { tmpdir } from 'node:os'
import { basename, dirname, join } from 'node:path'

import { pae } from '@baori/contract/signing'

import type { BuildError } from '../../src/errors/BuildError.js'
import type { ProjectRef } from '../../src/seams/signer.js'
import { keyIdOf, type Laptop } from '../../src/signer/index.js'

export const projectId = 'P-01M89HTRXP29V1Q0SWGP814FR5'

export const releaseType = 'application/vnd.baori.release.v1+json'

/** PAE bytes of a small release payload. */
export const releasePae = (): Uint8Array =>
  pae(releaseType, new TextEncoder().encode('{"release":1}'))

/** A fresh folder under the system temp folder, outside any project. */
export const tempFolder = (): Promise<string> => mkdtemp(join(tmpdir(), 'baori-signer-'))

/** A laptop whose home is the given folder and whose environment is exactly the given variables. */
export const laptopAt = (home: string, env: Readonly<Record<string, string>> = {}): Laptop => ({
  home,
  env: (name) => env[name],
  platform: process.platform,
})

/** A project folder inside the given folder. */
export async function projectIn(base: string): Promise<ProjectRef> {
  const root = join(base, 'project')
  await mkdir(join(root, '.baori'), { recursive: true })
  return { root, id: projectId }
}

/** A key pair made for one test, with its key id, SPKI base64 public key, public PEM and private PEM. */
export interface FakeKey {
  readonly keyid: string
  readonly publicKey: string
  readonly publicKeyPem: string
  readonly privatePem: string
}

/** A P-256 key, or an RSA key of the given size. */
export function fakeKey(rsaBits?: number): FakeKey {
  const pair =
    rsaBits === undefined
      ? generateKeyPairSync('ec', { namedCurve: 'prime256v1' })
      : generateKeyPairSync('rsa', { modulusLength: rsaBits })
  const spki = pair.publicKey.export({ type: 'spki', format: 'der' })
  return {
    keyid: keyIdOf(spki),
    publicKey: spki.toString('base64'),
    publicKeyPem: pair.publicKey.export({ type: 'spki', format: 'pem' }),
    privatePem: pair.privateKey.export({ type: 'pkcs8', format: 'pem' }),
  }
}

const prelude = (marker: string, key: FakeKey): string => `
const crypto = require('node:crypto')
const fs = require('node:fs')
const KEY = ${JSON.stringify(key.privatePem)}
const out = (value) => process.stdout.write(JSON.stringify(value) + '\\n')
const signed = (bytes) => crypto.sign('sha256', bytes, { key: KEY, dsaEncoding: 'der' }).toString('base64')
let input = ''
process.stdin.on('data', (chunk) => { input += chunk })
process.stdin.on('end', () => {
  fs.writeFileSync(${JSON.stringify(marker)}, input)
  const request = JSON.parse(input)
  const pae = Buffer.from(request.pae_base64 ?? '', 'base64')
`

/** A fake presence helper script at folder/name that records the request line it got in folder/name.request. */
export async function fakeHelper(
  folder: string,
  key: FakeKey,
  body: string | { body: string; name: string },
): Promise<string> {
  const named = typeof body === 'string' ? { body, name: 'helper.cjs' } : body
  const path = join(folder, named.name)
  await writeFile(
    path,
    `#!${process.execPath}\n${prelude(`${path}.request`, key)}\n${named.body}\n})\n`,
  )
  await chmod(path, 0o755)
  return path
}

/** The fake helper body that signs the PAE under its key as the protocol asks. */
export const goodBody =
  "out({ ok: true, key_id: request.key_id, scheme: 'ecdsa-p256-sha256', signature_base64: signed(pae) })"

/** Whether the fake helper at path ran. */
export async function helperRan(path: string): Promise<boolean> {
  return (await readdir(dirname(path))).includes(`${basename(path)}.request`)
}

/** The catalog code of a refusal, for assert.rejects. */
export const refusedWith =
  (code: string) =>
  (error: unknown): boolean =>
    (error as BuildError).code === code
