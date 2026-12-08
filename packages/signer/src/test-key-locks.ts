/**
 * The test keys of a project as one long-lived key generation (FR-48): the test key (ECDSA P-256) and the ML-DSA-65
 * key beside it, made silently when missing, with the same checks as testKeySigner. Only public keys and key ids
 * leave this file.
 */
import type { KeyRecord, SigningKey } from '@baori/contract/crypto'
import { keyRecordOf, lockSigningKey } from '@baori/contract/signing'

import { ECDSA, MLDSA, projectKey, unreadable } from './local-key.ts'
import { thisLaptop, type Laptop } from './places.ts'
import type { ProjectRef } from './types.ts'

/** The test keys of one project as one long-lived key generation: both locks and their key records. */
export interface TestKeyLocks {
  readonly generation: SigningKey[]
  readonly records: KeyRecord[]
}

/**
 * The test keys of a project as one key generation with both long-lived locks (ECDSA P-256 and ML-DSA-65), making a
 * missing key silently, with the same checks as testKeySigner. Its records let a verifier check both locks.
 */
export async function testKeyLocks(
  project: ProjectRef,
  laptop: Laptop = thisLaptop(),
): Promise<TestKeyLocks> {
  const keys = []
  for (const alg of [ECDSA, MLDSA]) {
    const key = await projectKey(project, laptop, { make: true, alg })
    if (key === undefined) throw unreadable()
    keys.push({ alg, key })
  }
  const dates = { generation: 'test', validFrom: new Date(0).toISOString() }
  return {
    generation: keys.map(({ alg, key }) => lockSigningKey(alg, key, dates.generation)),
    records: keys.map(({ alg, key }) => keyRecordOf(alg, key, dates)),
  }
}
