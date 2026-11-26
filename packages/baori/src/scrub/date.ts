/** Date detector: numeric, ISO and written-out dates in English, Dutch and German. */
import { findAll } from './support.js'
import type { Detector } from './support.js'

const months = [
  'january|february|march|april|may|june|july|august|september|october|november|december',
  'januari|februari|maart|mei|juni|juli|augustus|oktober',
  'januar|märz|maerz|dezember',
  'jan|feb|mar|mrt|apr|jun|jul|aug|sept|sep|oct|okt|nov|dec|dez|mär',
].join('|')
const year = String.raw`(?:19|20)\d{2}`
const day = String.raw`\d{1,2}(?:st|nd|rd|th|\.)?`
const written = [
  String.raw`(?<![\w])${day}\s+(?:of\s+)?(?:${months})\.?,?\s+${year}(?!\d)`,
  String.raw`(?<![\w])(?:${months})\.?\s+${day},?\s+${year}(?!\d)`,
]
const writtenPattern = new RegExp(written.join('|'), 'giu')
const numeric = /(?<![\d.\-/])(\d{1,4})([./-])(\d{1,2})\2(\d{1,4})(?!\d)/g

const inRange = (value: number, low: number, high: number): boolean => value >= low && value <= high

type Parts = readonly [string, string, string]

const partsOf = (match: RegExpExecArray): Parts => [match[1] ?? '', match[3] ?? '', match[4] ?? '']

const isoSound = ([year, month, day]: Parts): boolean =>
  inRange(Number(year), 1900, 2100) &&
  month.length === 2 &&
  day.length === 2 &&
  inRange(Number(month), 1, 12) &&
  inRange(Number(day), 1, 31)

const dayFirstSound = ([first, second, year]: Parts): boolean =>
  year.length === 4 &&
  inRange(Number(year), 1900, 2100) &&
  inRange(Number(first), 1, 31) &&
  inRange(Number(second), 1, 31) &&
  (Number(first) <= 12 || Number(second) <= 12)

const sound = (match: RegExpExecArray): boolean => {
  const parts = partsOf(match)
  return parts[0].length === 4 ? isoSound(parts) : dayFirstSound(parts)
}

/** Dates. A written-out date needs a year, so "may" and "march" as plain words stay quiet. */
export const dateDetector: Detector = (text) => [
  ...findAll(text, [writtenPattern, 'date']),
  ...findAll(text, [numeric, 'date'], (match) =>
    sound(match) ? { start: match.index, end: match.index + match[0].length } : undefined,
  ),
]
