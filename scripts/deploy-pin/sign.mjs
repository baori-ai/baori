// The signature half of scripts/deploy-pin.mjs: the cosign simple-signing payload, its check against the release
// public key and the one place a private key is read. No function here prints or returns key material.
import { spawnSync } from 'node:child_process'
import { Buffer } from 'node:buffer'
import { createPrivateKey, createPublicKey, verify } from 'node:crypto'
import { existsSync, readFileSync, realpathSync } from 'node:fs'
import { isAbsolute, join, relative } from 'node:path'

export const PIN_FILE = 'runtime/cmd/deploy/runtime-pin.json'
export const RELEASE_KEY_FILE = 'runtime/cmd/deploy/release-key.pub'
export const LICENCE_KEYS_FILE = 'runtime/internal/learning/licence/keys.json'
export const DOCS_KEY_FILE = 'packages/mcp/src/docs/docs-key.pub'
export const PARTS = ['runtime', 'connector']
const SIMPLE_SIGNING_TYPE = 'cosign container image signature'
const DIGEST = /^sha256:[0-9a-f]{64}$/

/** A refusal: a sentence that says what happened and the next step. */
export class PinError extends Error {}

export const refuse = (message) => {
  throw new PinError(message)
}

export const readText = (path) => (existsSync(path) ? readFileSync(path, 'utf8') : '')

/** The cosign simple-signing payload naming the repository and digest, as drivertest.Payload writes it. */
export const payloadOf = (repository, digest) =>
  Buffer.from(
    JSON.stringify({
      critical: {
        identity: { 'docker-reference': repository },
        image: { 'docker-manifest-digest': digest },
        type: SIMPLE_SIGNING_TYPE,
      },
      optional: null,
    }),
  )

/** repository@sha256:<64 hex>, split; anything else is refused. */
export const splitRef = (ref, part) => {
  const [repository, digest] = String(ref ?? '').split('@')
  if (!repository || !DIGEST.test(digest ?? ''))
    refuse(
      `The ${part} image must be named repository@sha256:<64 hex>, as the signed release lists it.`,
    )
  return { repository, digest }
}

/** The ASN.1 DER signature inside a cosign bundle, an older bundle or a plain base64 signature. */
const derOf = (signature) => {
  const text = signature.toString('utf8').trim()
  if (!text.startsWith('{')) return Buffer.from(text, 'base64')
  const bundle = JSON.parse(text)
  return Buffer.from(bundle.messageSignature?.signature ?? bundle.base64Signature ?? '', 'base64')
}

const names = (document, { repository, digest }) => {
  const critical = document?.critical ?? {}
  const signedFor = String(critical.identity?.['docker-reference'] ?? '').split('@')[0]
  return (
    critical.type === SIMPLE_SIGNING_TYPE &&
    critical.image?.['docker-manifest-digest'] === digest &&
    signedFor === repository
  )
}

/** Whether the signature over the payload verifies with the public key and the payload names this image. */
export const verifies = (publicKey, image, { payload, signature }) => {
  try {
    if (!names(JSON.parse(payload.toString('utf8')), image)) return false
    return verify('sha256', payload, { key: publicKey, dsaEncoding: 'der' }, derOf(signature))
  } catch {
    return false
  }
}

/** The committed release public key; empty or unreadable is refused. */
export const releaseKey = (root) => {
  const text = readText(join(root, RELEASE_KEY_FILE))
  if (text.trim() === '')
    refuse(`${RELEASE_KEY_FILE} is empty. Commit Baori's release public key first.`)
  try {
    return createPublicKey(text)
  } catch {
    return refuse(`${RELEASE_KEY_FILE} is not a PEM public key. Commit Baori's release public key.`)
  }
}

const loadPrivate = (pem, where) => {
  try {
    return createPrivateKey(pem)
  } catch {
    return refuse(
      `${where} holds no private key Node can read. Give the release private key in PEM form.`,
    )
  }
}

const inside = (root, path) => {
  const from = relative(realpathSync(root), realpathSync(path))
  return from === '' || (!from.startsWith('..') && !isAbsolute(from))
}

/** The private key: only from a --key path outside the repository or the owner's macOS keychain. */
export const privateKeyOf = (root, flags) => {
  if (flags.key !== undefined) {
    if (!existsSync(flags.key))
      refuse('The --key file is not there. Give the path of the release private key.')
    if (inside(root, flags.key))
      refuse(
        'The --key file is inside the repository. Keep the private key outside it, then fill again.',
      )
    return loadPrivate(readFileSync(flags.key), 'The --key file')
  }
  const found = spawnSync('security', ['find-generic-password', '-s', flags.keychain, '-w'], {
    encoding: 'utf8',
  })
  if (found.status !== 0)
    refuse(`The keychain holds no item named ${flags.keychain}. Add the release key there first.`)
  return loadPrivate(found.stdout.trim(), `The keychain item ${flags.keychain}`)
}
