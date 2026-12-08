/** AES-256-GCM over node:crypto only (FR-6, FR-46): a 32-byte key, a 12-byte nonce and a 16-byte tag. Cipher id 0x01. */
import { createCipheriv, createDecipheriv, type KeyObject } from 'node:crypto'

import type { SealDriver } from './conformance.js'

const TAG = 16

const fits = (key: KeyObject): boolean => key.type === 'secret' && key.symmetricKeySize === 32

/** The aes-256-gcm driver. */
export const aes256Gcm: SealDriver = {
  kind: 'seal',
  name: 'aes-256-gcm',
  cipherId: 0x01,
  keySize: 32,
  nonceSize: 12,
  fits,
  seal({ key, nonce, data, ad }) {
    if (!fits(key)) throw new TypeError('not an AES-256 key')
    const cipher = createCipheriv('aes-256-gcm', key, nonce, { authTagLength: TAG })
    cipher.setAAD(ad)
    const body = Buffer.concat([cipher.update(data), cipher.final(), cipher.getAuthTag()])
    return new Uint8Array(body)
  },
  open({ key, nonce, data, ad }) {
    if (!fits(key)) throw new TypeError('not an AES-256 key')
    if (data.length < TAG) throw new TypeError('sealed value too short')
    const decipher = createDecipheriv('aes-256-gcm', key, nonce, { authTagLength: TAG })
    decipher.setAAD(ad)
    decipher.setAuthTag(data.subarray(data.length - TAG))
    const body = data.subarray(0, data.length - TAG)
    return new Uint8Array(Buffer.concat([decipher.update(body), decipher.final()]))
  },
}
