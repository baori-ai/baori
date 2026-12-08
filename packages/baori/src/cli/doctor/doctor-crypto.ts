import type { CryptoReport } from '@baori/contract/crypto'
import { newLockKey } from '@baori/contract/signing'

const day = 86_400_000

/** Whether this Node can make ML-DSA-65 keys: false when its OpenSSL is below 3.5. */
export function nodeHasMlDsa(): boolean {
  try {
    newLockKey('ml-dsa-65')
    return true
  } catch {
    return false
  }
}

/** What the crypto warnings of doctor look at. */
export interface CryptoCheck {
  /** The probe for ML-DSA; the real one tries to make a key. */
  readonly probe?: () => boolean
  /** The crypto report when the guard could be asked, else none. */
  readonly report?: Pick<CryptoReport, 'stillAccepted' | 'keys'> &
    Partial<Pick<CryptoReport, 'keyStore'>>
  readonly now: Date
}

const midnight = (date: Date): number =>
  Date.UTC(date.getUTCFullYear(), date.getUTCMonth(), date.getUTCDate())

const dayOf = (iso: string): number => Math.floor(Date.parse(`${iso}T00:00:00Z`) / day)

/** The still-accepted entries ending within 30 days (or already ended). */
function endingSoon(report: CryptoCheck['report'], now: Date): string[] {
  return (report?.stillAccepted ?? [])
    .filter((a) => dayOf(a.endDate) - Math.floor(midnight(now) / day) <= 30)
    .map(
      (a) =>
        `The still-accepted ${a.algorithm} for ${a.job} ends on ${a.endDate}, so move whatever uses it to the current algorithm before then.`,
    )
}

/** Each crypto warning, one sentence naming the fix. Empty when all is well. */
export function cryptoWarnings({ probe = nodeHasMlDsa, report, now }: CryptoCheck): string[] {
  const noMlDsa = probe()
    ? []
    : [
        'This Node cannot make ML-DSA signatures because its OpenSSL is below 3.5, so update Node to a release built with OpenSSL 3.5 or newer.',
      ]
  const overdue = (report?.keys ?? [])
    .filter((k) => k.overdue)
    .map(
      (k) =>
        `The ${k.purpose} key ${k.keyId} is overdue for a change, so start the key change for it now.`,
    )
  const unsaved =
    report?.keyStore?.backend === 'filestore' && !report.keyStore.persistent
      ? [
          "The crypto key folder sits on the container's own writable layer, so mount a volume there or the keys are lost when the container is replaced.",
        ]
      : []
  return [...noMlDsa, ...endingSoon(report, now), ...overdue, ...unsaved]
}
