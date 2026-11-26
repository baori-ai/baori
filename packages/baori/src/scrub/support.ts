/** Shared pieces of the detectors: the detector type, the pattern walker and the three checksums. */
import type { ScanKind, ScanSpan } from '../seams/scrub.js'

/** Finds the spans of one or more kinds in text. */
export type Detector = (text: string) => ScanSpan[]

/** Where an accepted match sits, or nothing when the match is refused. */
type Pick = (match: RegExpExecArray) => { start: number; end: number } | undefined

/** A global pattern and the kind its accepted matches count as. */
export type Rule = readonly [pattern: RegExp, kind: ScanKind]

/** Walks every match of a global pattern and keeps the accepted ones as spans of one kind. */
export function findAll(text: string, [pattern, kind]: Rule, pick?: Pick): ScanSpan[] {
  const spans: ScanSpan[] = []
  const walker = new RegExp(pattern.source, pattern.flags)
  for (let match = walker.exec(text); match !== null; match = walker.exec(text)) {
    const at = pick ? pick(match) : { start: match.index, end: match.index + match[0].length }
    if (at) spans.push({ kind, ...at })
  }
  return spans
}

/** The digits of a text, nothing else. */
export const digitsOf = (text: string): string => text.replace(/\D/g, '')

/** The IBAN checksum: rearranged and read as a number, the remainder by 97 is 1. */
export function mod97(compact: string): boolean {
  const moved = compact.slice(4) + compact.slice(0, 4)
  let rest = 0
  for (const char of moved.toUpperCase()) {
    const value = /\d/.test(char) ? Number(char) : char.charCodeAt(0) - 55
    if (value < 0 || value > 35) return false
    rest = (rest * (value > 9 ? 100 : 10) + value) % 97
  }
  return rest === 1
}

/** The card checksum. */
export function luhn(digits: string): boolean {
  let sum = 0
  for (let at = 0; at < digits.length; at += 1) {
    let value = Number(digits[digits.length - 1 - at])
    if (at % 2 === 1) value = value * 2 > 9 ? value * 2 - 9 : value * 2
    sum += value
  }
  return digits.length > 0 && sum % 10 === 0
}

/** The Dutch citizen number check (the eleven test) over nine digits. */
export function elevenTest(digits: string): boolean {
  if (digits.length !== 9) return false
  let sum = 0
  for (let at = 0; at < 8; at += 1) sum += Number(digits[at]) * (9 - at)
  sum -= Number(digits[8])
  return sum % 11 === 0
}
