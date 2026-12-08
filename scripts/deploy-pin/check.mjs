// The pre-publish check of scripts/deploy-pin.mjs: every pin field and public key file is filled, each pin verifies
// against the release key and names the published digest, and no tracked file holds a private key.
import { Buffer } from 'node:buffer'
import { join } from 'node:path'
import { scanPrivateKeys } from './scan.mjs'
import {
  DOCS_KEY_FILE,
  LICENCE_KEYS_FILE,
  PARTS,
  PIN_FILE,
  RELEASE_KEY_FILE,
  readText,
  splitRef,
  verifies,
} from './sign.mjs'
import { locksVerify, releaseKey } from './locks.mjs'

const hasContent = (value) => {
  if (typeof value === 'string') return value.trim() !== ''
  if (Array.isArray(value)) return value.some(hasContent)
  return value !== null && typeof value === 'object' && Object.values(value).some(hasContent)
}

const readJSON = (path) => {
  try {
    return JSON.parse(readText(path))
  } catch {
    return null
  }
}

/** Every public_key field in the licence key file, by its path, such as keys.momo.public_key. */
const publicKeys = (value, path = []) => {
  if (value === null || typeof value !== 'object') return []
  return Object.entries(value).flatMap(([name, inner]) =>
    name === 'public_key'
      ? [[[...path, name].join('.'), inner]]
      : publicKeys(inner, [...path, name]),
  )
}

const emptyLicenceKeys = (root) => {
  const found = publicKeys(readJSON(join(root, LICENCE_KEYS_FILE)))
  if (found.length === 0) return [`${LICENCE_KEYS_FILE} is empty`]
  return found
    .filter(([, key]) => !hasContent(key))
    .map(([path]) => `${LICENCE_KEYS_FILE} ${path} is empty`)
}

const emptyKeys = (root) => [
  ...[RELEASE_KEY_FILE, DOCS_KEY_FILE]
    .filter((file) => readText(join(root, file)).trim() === '')
    .map((file) => `${file} is empty`),
  ...emptyLicenceKeys(root),
]

const emptyFields = (pin) =>
  PARTS.flatMap((part) =>
    ['image', 'payload', 'signature', 'locks']
      .filter((field) => !hasContent(pin?.[part]?.[field]))
      .map((field) => `${PIN_FILE} ${part}.${field} is empty`),
  )

const partProblems = ({ key, pin, part, flags }) => {
  const image = splitRef(pin[part].image, part)
  const signed = {
    payload: Buffer.from(pin[part].payload, 'base64'),
    signature: Buffer.from(pin[part].signature, 'base64'),
  }
  const problems = []
  if (!verifies(key.ecdsa, image, signed))
    problems.push(`${PIN_FILE} ${part} signature does not verify against ${RELEASE_KEY_FILE}`)
  if (!locksVerify(key.records, signed.payload, pin[part].locks))
    problems.push(`${PIN_FILE} ${part} does not carry both of Baori's release locks`)
  const published = flags[`${part}-digest`]
  if (published !== undefined && published !== image.digest)
    problems.push(`${PIN_FILE} ${part} digest is not the published ${published}`)
  return problems
}

const pinProblems = (root, flags) => {
  const pin = readJSON(join(root, PIN_FILE))
  if (pin === null) return [`${PIN_FILE} is not readable`]
  const empty = emptyFields(pin)
  if (empty.length > 0 || readText(join(root, RELEASE_KEY_FILE)).trim() === '') return empty
  const key = releaseKey(root)
  return PARTS.flatMap((part) => partProblems({ key, pin, part, flags }))
}

/** Every problem that stops a publish, each naming its file and field; none means ready. */
export const check = (root, flags = {}) => {
  const problems = [...pinProblems(root, flags), ...emptyKeys(root)]
  if (flags.scan === 'off') return problems
  return [...problems, ...scanPrivateKeys(root).map((file) => `${file} holds a private key block`)]
}
