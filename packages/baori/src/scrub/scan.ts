/** The scanner: every detector in priority order, overlaps settled in favour of the stronger detector. */
import { addressDetector } from './address.js'
import { cardDetector, ibanDetector } from './bank.js'
import { emailDetector, phoneDetector } from './contact.js'
import { dateDetector } from './date.js'
import { accountDetector, nationalDetector, orderDetector } from './ids.js'
import { ipDetector } from './network.js'
import type { Detector } from './support.js'
import { scanKinds } from '../seams/scrub.js'
import type { ScanCount, ScanResult, ScanSpan, Scanner } from '../seams/scrub.js'

/** Checksummed and shaped detectors first, so a weaker pattern never claims the same characters. */
const detectors: readonly Detector[] = [
  ibanDetector,
  cardDetector,
  emailDetector,
  ipDetector,
  nationalDetector,
  dateDetector,
  phoneDetector,
  orderDetector,
  accountDetector,
  addressDetector,
]

const overlaps = (one: ScanSpan, other: ScanSpan): boolean =>
  one.start < other.end && other.start < one.end

/**
 * Scans text for personal data. It returns kinds, counts and spans only, never the found text. Names are not found
 * here (no checksum or shape names one); the hook asks about them in words instead.
 */
export const scanText: Scanner = (text: string): ScanResult => {
  const kept: ScanSpan[] = []
  for (const detector of detectors) {
    for (const span of detector(text)) {
      if (!kept.some((other) => overlaps(span, other))) kept.push(span)
    }
  }
  const spans = kept.sort((one, other) => one.start - other.start)
  const kinds: ScanCount[] = []
  for (const kind of scanKinds) {
    const count = spans.filter((span) => span.kind === kind).length
    if (count > 0) kinds.push({ kind, count })
  }
  return { kinds, spans }
}
