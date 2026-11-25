/**
 * The scrub seam: a Scanner reads text and returns the kinds of personal data it found, with counts and the spans
 * where each sits. The case file, the scrub hook and the release checks all scan through this one type.
 */
import type { CaseFile } from '@baori/contract'

/** One kind of personal data, a scrub kind of case.json. */
export type ScanKind = CaseFile['scrub']['replaced'][number]['kind']

/** The kinds of personal data a scanner names, exactly the scrub kinds of case.json, in its order. */
export const scanKinds: readonly ScanKind[] = [
  'name',
  'email',
  'phone',
  'address',
  'account_id',
  'order_id',
  'iban',
  'national_id',
  'ip_address',
  'date',
  'amount_unique',
  'other',
]

/** How many times one kind was found. */
export interface ScanCount {
  readonly kind: ScanKind
  readonly count: number
}

/** Where one finding sits in the text: start inclusive, end exclusive, in UTF-16 code units. */
export interface ScanSpan {
  readonly kind: ScanKind
  readonly start: number
  readonly end: number
}

/** What a scan found: kinds and counts for the record and the person, spans for the rewrite. */
export interface ScanResult {
  readonly kinds: readonly ScanCount[]
  readonly spans: readonly ScanSpan[]
}

/** Scans text for personal data. It never keeps or returns the found text itself. */
export type Scanner = (text: string) => ScanResult
