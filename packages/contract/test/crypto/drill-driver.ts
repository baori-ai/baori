/**
 * The test-only swap-drill drivers (FR-33, AC-73). They live under test/ so a release package never carries them, and
 * they wrap node:crypto only. Each job gets a driver of a different algorithm from the shipped one, so a swap is real.
 * The sealing driver is named swap-drill with the test-only cipher id 0xFE; the registry keys drivers by name, so the
 * other jobs' drill drivers are named swap-drill-<job>.
 */
import {
  createCipheriv,
  createDecipheriv,
  createHash,
  createHmac,
  generateKeyPairSync,
  hkdfSync,
  createPublicKey,
  sign,
  verify,
  type KeyObject,
} from 'node:crypto'

import type {
  Driver,
  DigestDriver,
  KdfDriver,
  MacDriver,
  SealDriver,
  SignDriver,
} from '../../src/crypto/drivers/conformance.js'

const TAG = 16
const secret = (key: KeyObject): boolean => key.type === 'secret' && (key.symmetricKeySize ?? 0) > 0

const signing: SignDriver = {
  kind: 'sign',
  name: 'swap-drill-sign',
  fits: (key) => key.asymmetricKeyType === 'ed25519',
  newKey: () => generateKeyPairSync('ed25519'),
  sign(key, message) {
    if (!signing.fits(key)) throw new TypeError('not an Ed25519 key')
    return new Uint8Array(sign(null, message, key))
  },
  verify(key, message, signature) {
    if (!signing.fits(key)) throw new TypeError('not an Ed25519 key')
    return verify(null, message, key, signature)
  },
  encode: (key) =>
    new Uint8Array(
      (key.type === 'private' ? createPublicKey(key) : key).export({ type: 'spki', format: 'der' }),
    ),
  decode(raw) {
    const key = createPublicKey({ key: Buffer.from(raw), format: 'der', type: 'spki' })
    if (key.asymmetricKeyType !== 'ed25519') throw new TypeError('not an Ed25519 key')
    return key
  },
}

const sealing: SealDriver = {
  kind: 'seal',
  name: 'swap-drill',
  cipherId: 0xfe,
  keySize: 32,
  nonceSize: 12,
  fits: (key) => key.type === 'secret' && key.symmetricKeySize === 32,
  seal({ key, nonce, data, ad }) {
    if (!sealing.fits(key)) throw new TypeError('not a 32-byte key')
    const cipher = createCipheriv('chacha20-poly1305', key, nonce, { authTagLength: TAG })
    cipher.setAAD(ad, { plaintextLength: data.length })
    return new Uint8Array(Buffer.concat([cipher.update(data), cipher.final(), cipher.getAuthTag()]))
  },
  open({ key, nonce, data, ad }) {
    if (!sealing.fits(key)) throw new TypeError('not a 32-byte key')
    if (data.length < TAG) throw new TypeError('sealed value too short')
    const decipher = createDecipheriv('chacha20-poly1305', key, nonce, { authTagLength: TAG })
    decipher.setAAD(ad, { plaintextLength: data.length })
    decipher.setAuthTag(data.subarray(data.length - TAG))
    const body = data.subarray(0, data.length - TAG)
    return new Uint8Array(Buffer.concat([decipher.update(body), decipher.final()]))
  },
}

const stamping: MacDriver = {
  kind: 'mac',
  name: 'swap-drill-mac',
  fits: secret,
  mac(key, message) {
    if (!secret(key)) throw new TypeError('not a secret key')
    return new Uint8Array(createHmac('sha512', key).update(message).digest())
  },
}

const splitting: KdfDriver = {
  kind: 'kdf',
  name: 'swap-drill-kdf',
  fits: secret,
  derive({ secret: key, salt, info, n }) {
    if (!secret(key)) throw new TypeError('not a secret key')
    return new Uint8Array(hkdfSync('sha512', key, salt, info, n))
  },
}

const digesting: DigestDriver = {
  kind: 'digest',
  name: 'swap-drill-digest',
  size: 64,
  digest: (message) => new Uint8Array(createHash('sha512').update(message).digest()),
}

/** Every drill driver, to register once. */
export const drillDrivers: readonly Driver[] = [signing, sealing, stamping, splitting, digesting]

/** The algorithm name each drill driver answers to, by job. */
export const drillName = {
  'signing.longLived': signing.name,
  'signing.request': signing.name,
  sealing: sealing.name,
  mac: stamping.name,
  keyedDigest: stamping.name,
  kdf: splitting.name,
  digest: digesting.name,
} as const
