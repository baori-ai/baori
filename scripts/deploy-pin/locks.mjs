// The lock half of scripts/deploy-pin.mjs: the release key generation release-key.pub holds (a list of key records),
// Baori's two release locks over an image payload, and the one place the lock keys are read. No function here prints
// or returns key material.
import { Buffer } from 'node:buffer'
import { spawnSync } from 'node:child_process'
import { existsSync, readFileSync } from 'node:fs'
import { join } from 'node:path'

import { cryptoSuite, decodePublicKey, keyId, verifyLongLived } from '@baori/contract/crypto'
import { lockSigningKey, pae, signLongLivedEnvelope } from '@baori/contract/signing'

import { RELEASE_KEY_FILE, inside, loadPrivate, readText, refuse } from './sign.mjs'

/** The DSSE payload type Baori's two release locks sign under, as runtime/internal/imagesig names it. */
export const LOCK_TYPE = 'application/vnd.baori.release.v1+json'

const notRecords = () =>
  refuse(
    `${RELEASE_KEY_FILE} is not a list of Baori's release key records. Commit the release key generation.`,
  )

/** The key records of release-key.pub: one generation, one key of each lock the suite names, each key id derived. */
const recordsOf = (text) => {
  let records
  try {
    records = JSON.parse(text)
  } catch {
    return notRecords()
  }
  if (!Array.isArray(records) || records.length === 0) return notRecords()
  const required = cryptoSuite.signing.longLived.split('+')
  const whole =
    records.length === required.length &&
    required.every((alg) => records.filter((one) => one?.alg === alg).length === 1) &&
    records.every((one) => one.generation === records[0].generation)
  const derived = records.every(
    (one) =>
      typeof one?.pub === 'string' && keyId(one.alg, Buffer.from(one.pub, 'base64url')) === one.kid,
  )
  return whole && derived ? records : notRecords()
}

/** The committed release key generation: its records and the ECDSA key the cosign signature verifies with. */
export const releaseKey = (root) => {
  const text = readText(join(root, RELEASE_KEY_FILE))
  if (text.trim() === '')
    refuse(`${RELEASE_KEY_FILE} is empty. Commit Baori's release public keys first.`)
  const records = recordsOf(text)
  const ecdsa = records.find((one) => one.alg === 'ecdsa-p256-sha256')
  return { records, ecdsa: decodePublicKey(ecdsa) }
}

/** Whether both of Baori's locks verify over the image payload under one generation of the release records. */
export const locksVerify = (records, payload, locks) => {
  try {
    verifyLongLived(records, pae(LOCK_TYPE, payload), locks)
    return true
  } catch {
    return false
  }
}

const lockAlgOf = (key) =>
  key.asymmetricKeyType === 'ml-dsa-65' ? 'ml-dsa-65' : 'ecdsa-p256-sha256'

/** The two locks of an image payload, signed with the stored release lock generation held outside the repository. */
export const signLocks = async (generation, payload) => {
  const envelope = await signLongLivedEnvelope(LOCK_TYPE, payload, generation)
  return envelope.signatures
}

/** The lock signing keys of the secret JSON {generation, validFrom, keys:[PKCS#8 DER base64 or PEM]}. */
export const lockKeysOf = (text, where) => {
  let stored
  try {
    stored = JSON.parse(text)
  } catch {
    return refuse(`${where} is not the JSON of Baori's release lock generation.`)
  }
  if (!Array.isArray(stored?.keys) || typeof stored.generation !== 'string')
    refuse(`${where} is not the JSON of Baori's release lock generation.`)
  return stored.keys.map((value) => {
    const key = loadPrivate(
      String(value).includes('-----BEGIN')
        ? String(value).replace(/\\n/gu, '\n')
        : { key: Buffer.from(String(value), 'base64'), format: 'der', type: 'pkcs8' },
      where,
    )
    return lockSigningKey(lockAlgOf(key), key, stored.generation)
  })
}

const keychainText = (service) => {
  const found = spawnSync('security', ['find-generic-password', '-s', service, '-w'], {
    encoding: 'utf8',
  })
  if (found.status !== 0)
    refuse(`The keychain holds no item named ${service}. Add the release lock keys there first.`)
  return found.stdout.trim()
}

/** The stored release lock generation as signing keys: from --locks-key (outside the repository) or --locks-keychain. */
export const lockGenerationOf = (root, flags) => {
  const file = flags['locks-key']
  if (file !== undefined) {
    if (!existsSync(file))
      refuse('The --locks-key file is not there. Give the file with the release lock keys.')
    if (inside(root, file))
      refuse(
        'The --locks-key file is inside the repository. Keep the lock keys outside it, then fill again.',
      )
    return lockKeysOf(readFileSync(file, 'utf8'), 'The --locks-key file')
  }
  return lockKeysOf(
    keychainText(flags['locks-keychain']),
    `The keychain item ${flags['locks-keychain']}`,
  )
}

/** The locks of a part taken from the signed release: a list of {keyid, sig}, or a DSSE envelope's signatures. */
export const locksFromFile = (path, part) => {
  if (!existsSync(path))
    refuse(`The --${part}-locks file is not there. Give the locks of the signed release.`)
  let value
  try {
    value = JSON.parse(readFileSync(path, 'utf8'))
  } catch {
    return refuse(`The --${part}-locks file is not JSON. Give the locks of the signed release.`)
  }
  const list = Array.isArray(value) ? value : value?.signatures
  if (!Array.isArray(list))
    refuse(`The --${part}-locks file holds no list of locks. Give the locks of the signed release.`)
  return list.map(({ keyid, sig }) => ({ keyid, sig }))
}
