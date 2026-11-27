/**
 * Where the keyless client signs: the Fulcio and the Rekor the trusted root names, the same root the verifiers check
 * against. A private Sigstore is one setting, BAORI_SIGSTORE_TRUSTED_ROOT, the path of its own trusted root file;
 * its endpoints and its keys then come from that file together, so the client never signs where it does not verify.
 */
import { readFileSync } from 'node:fs'
import { isAbsolute, join } from 'node:path'

import { loadTrustedRoot, type LoadedRoot } from '@baori/contract/signing'

import { releaseInputBroken, releaseSignFailed } from '../release-errors.js'

/** The setting that names a private Sigstore's trusted root file. */
export const privateSigstoreSetting = 'BAORI_SIGSTORE_TRUSTED_ROOT'

/** The root the client signs and checks under, and the two endpoints it names. */
export interface KeylessSetting {
  readonly root: LoadedRoot
  readonly fulcio: string
  readonly rekor: string
}

type Node = Record<string, unknown>

const nodes = (value: unknown): Node[] =>
  Array.isArray(value)
    ? value.filter((one): one is Node => typeof one === 'object' && one !== null)
    : []

const validFor = (holder: Node | undefined): Node | undefined => {
  const window = holder?.validFor
  return typeof window === 'object' && window !== null ? (window as Node) : undefined
}

const inForce = (holder: Node | undefined, now: Date): boolean => {
  const window = validFor(holder)
  const start = typeof window?.start === 'string' ? Date.parse(window.start) : Number.NaN
  const end = typeof window?.end === 'string' ? Date.parse(window.end) : Infinity
  return start <= now.getTime() && now.getTime() < end
}

const urlOf = (value: unknown): string | undefined =>
  typeof value === 'string' && /^https:\/\/[!-~]+$/u.test(value)
    ? value.replace(/\/+$/u, '')
    : undefined

const keyOf = (log: Node): Node | undefined =>
  typeof log.publicKey === 'object' && log.publicKey !== null ? (log.publicKey as Node) : undefined

/** The endpoints a root names in force at now: its last Fulcio, and its last Rekor with a P-256 key (the v1 API). */
export function settingOf(root: LoadedRoot, now: Date): KeylessSetting {
  const fulcio = nodes(root.sigstore.certificateAuthorities)
    .filter((ca) => inForce(ca, now))
    .map((ca) => urlOf(ca.uri))
    .findLast((url) => url !== undefined)
  const rekor = nodes(root.sigstore.tlogs)
    .filter((log) => keyOf(log)?.keyDetails === 'PKIX_ECDSA_P256_SHA_256')
    .filter((log) => inForce(keyOf(log), now))
    .map((log) => urlOf(log.baseUrl))
    .findLast((url) => url !== undefined)
  if (fulcio === undefined || rekor === undefined)
    throw releaseSignFailed('the Sigstore trusted root names no Fulcio and Rekor in force')
  return { root, fulcio, rekor }
}

/** The root to sign under: the private one the setting names, else the one the verifier ships. */
export function rootFor(
  env: (name: string) => string | undefined,
  cwd: string,
  shipped: () => LoadedRoot,
): LoadedRoot {
  const path = env(privateSigstoreSetting)
  if (path === undefined || path === '') return shipped()
  let bytes: Buffer
  try {
    bytes = readFileSync(isAbsolute(path) ? path : join(cwd, path))
  } catch {
    throw releaseInputBroken(privateSigstoreSetting, 'the file it names is not readable')
  }
  const loaded = loadTrustedRoot(bytes)
  if (!loaded.ok)
    throw releaseInputBroken(privateSigstoreSetting, 'the file it names is not a trusted root file')
  return loaded.root
}
