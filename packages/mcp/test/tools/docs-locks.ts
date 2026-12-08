import { Buffer } from 'node:buffer'
import { sign, type KeyObject } from 'node:crypto'

import type { KeyRecord, Signature } from '@baori/contract/crypto'
import { keyRecordOf, newLockKey } from '@baori/contract/signing'

import { DOCS_PAYLOAD_TYPE, pae } from '../../src/docs/bundle.ts'

/** The two long-lived locks of the docs key, in suite order. */
export const DOCS_LOCKS = ['ecdsa-p256-sha256', 'ml-dsa-65'] as const

/** One of the two locks. */
export type DocsLock = (typeof DOCS_LOCKS)[number]

/** A per-test docs key generation: both lock keys, their key records and a synchronous bundle signer. */
export interface DocsLocks {
  /** The key records as docs-key.pub holds them. */
  readonly keyText: string
  readonly records: KeyRecord[]
  /** The private keys in PKCS8 PEM, for the build script. */
  readonly privatePems: Readonly<Record<DocsLock, string>>
  /** A signed docs envelope over the content, with the locks named (both by default). */
  readonly signed: (content: unknown, locks?: readonly DocsLock[]) => string
}

/** The signature one lock makes over the bytes: DER ECDSA over SHA-256, or ML-DSA-65 over the bytes themselves. */
const lockSign = (alg: DocsLock, key: KeyObject, bytes: Buffer): Buffer =>
  alg === 'ecdsa-p256-sha256' ? sign('sha256', bytes, key) : sign(null, bytes, key)

/** A fresh docs key generation for one test: the test-only override of the committed docs key records. */
export function docsLocks(generation = 'docs-test'): DocsLocks {
  const [ecdsa, mldsa] = DOCS_LOCKS.map((alg) => newLockKey(alg)) as [KeyObject, KeyObject]
  const keys = [
    { alg: DOCS_LOCKS[0], key: ecdsa },
    { alg: DOCS_LOCKS[1], key: mldsa },
  ]
  const records = keys.map(({ alg, key }) =>
    keyRecordOf(alg, key, { generation, validFrom: '2026-01-01T00:00:00.000Z' }),
  )
  const pem = (key: KeyObject): string => key.export({ type: 'pkcs8', format: 'pem' })
  return {
    keyText: JSON.stringify(records),
    records,
    privatePems: {
      'ecdsa-p256-sha256': pem(ecdsa),
      'ml-dsa-65': pem(mldsa),
    },
    signed: (content, locks = DOCS_LOCKS) => {
      const bytes = Buffer.from(JSON.stringify(content))
      const signed = pae(DOCS_PAYLOAD_TYPE, bytes)
      const signatures: Signature[] = keys
        .map((one, i) => ({ ...one, kid: records[i]?.kid ?? '' }))
        .filter(({ alg }) => locks.includes(alg))
        .map(({ alg, key, kid }) => ({
          keyid: kid,
          sig: lockSign(alg, key, signed).toString('base64'),
        }))
      return JSON.stringify({
        payloadType: DOCS_PAYLOAD_TYPE,
        payload: bytes.toString('base64'),
        signatures,
      })
    },
  }
}
