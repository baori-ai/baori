/**
 * Which algorithms a job still reads at a given day. A stillAccepted entry is read through its endDate; after it the
 * entry is simply not accepted and a read under it is refused. A passed date never stops the suite loading
 * (D-01M99DE0R4KVKKWAA7N2R9JZJH).
 */
import { algorithmsOf, CryptoRefusal } from './suite.js'
import type { CryptoSuite, Job } from './types.js'

/** What is being read: the job and the algorithm the stored value names. */
export interface Use {
  job: Job
  algorithm: string
}

/** Whether the use is allowed at the day today (YYYY-MM-DD): the suite's own algorithm, or an in-date stillAccepted one. */
export function accepts(suite: CryptoSuite, use: Use, today: string): boolean {
  if (algorithmsOf(suite, use.job).includes(use.algorithm)) return true
  return suite.stillAccepted.some(
    (entry) => entry.job === use.job && entry.algorithm === use.algorithm && entry.endDate >= today,
  )
}

/** A refusal for a read under a stillAccepted entry whose end date has passed; undefined for any other read. */
export function expiredRead(
  suite: CryptoSuite,
  use: Use,
  today: string,
): CryptoRefusal | undefined {
  const entry = suite.stillAccepted.find(
    (one) => one.job === use.job && one.algorithm === use.algorithm && one.endDate < today,
  )
  return entry === undefined
    ? undefined
    : new CryptoRefusal(
        use.job,
        `${use.algorithm} for ${use.job} was accepted only until ${entry.endDate}; re-seal the data with ${algorithmsOf(suite, use.job).join('+')}.`,
      )
}
