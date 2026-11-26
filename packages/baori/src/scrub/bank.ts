/** Bank detectors: IBANs with the mod-97 checksum and card numbers with Luhn. */
import { digitsOf, findAll, luhn, mod97 } from './support.js'
import type { Detector } from './support.js'
import type { ScanSpan } from '../seams/scrub.js'

/** The IBAN length of each country that issues one, as country code and length pairs. */
const ibanLengths = new Map(
  (
    'AD24 AE23 AL28 AT20 AZ28 BA20 BE16 BG22 BH22 BR29 BY28 CH21 CR22 CY28 CZ24 DE22 DK18 DO28 EE20 ' +
    'EG29 ES24 FI18 FO18 FR27 GB22 GE22 GI23 GL18 GR27 GT28 HR21 HU28 IE22 IL23 IQ23 IS26 IT27 JO30 ' +
    'KW30 KZ20 LB28 LC32 LI21 LT20 LU20 LV21 MC27 MD24 ME22 MK19 MR27 MT31 MU30 NL18 NO15 PK24 PL28 ' +
    'PS29 PT25 QA29 RO24 RS22 SA24 SC31 SE24 SI19 SK24 SM27 ST25 SV28 TL23 TN24 TR26 UA29 VA22 VG24 XK20'
  )
    .split(' ')
    .map((pair) => [pair.slice(0, 2), Number(pair.slice(2))] as const),
)

const head = /(?<![A-Za-z0-9])[A-Z]{2}[ -]?\d{2}/gi
const chunk = /[ -]?[A-Z0-9]{1,4}/iy

/** The ends the grouped characters after an IBAN head can reach, shortest first. */
function reach(text: string, from: number): number[] {
  const ends: number[] = []
  let at = from
  for (;;) {
    chunk.lastIndex = at
    const hit = chunk.exec(text)
    if (!hit || ends.length >= 9) return ends
    at += hit[0].length
    ends.push(at)
  }
}

const acceptsIban = (text: string, start: number, end: number): boolean => {
  if (/[A-Za-z0-9]/.test(text[end] ?? ' ')) return false
  const compact = text.slice(start, end).replace(/[ -]/g, '').toUpperCase()
  return ibanLengths.get(compact.slice(0, 2)) === compact.length && mod97(compact)
}

/** IBANs, with or without the groups of four (spaces or dashes), kept only when the country length and mod-97 checksum hold. */
export const ibanDetector: Detector = (text) => {
  const spans: ScanSpan[] = []
  let resume = 0
  head.lastIndex = 0
  for (let hit = head.exec(text); hit !== null; hit = head.exec(text)) {
    if (hit.index < resume) continue
    const ends = reach(text, hit.index + hit[0].length).reverse()
    const end = ends.find((candidate) => acceptsIban(text, hit.index, candidate))
    if (end === undefined) continue
    spans.push({ kind: 'iban', start: hit.index, end })
    resume = end
  }
  return spans
}

/** A run of digit groups: spaces or dashes between groups, or dots between groups of four. */
const digitRun = /(?<![A-Za-z\d])\d+(?:(?:[ -]|\.(?=\d{4}(?!\d)))\d+)*/g
const ibanHeadBefore = /(?<![A-Za-z0-9])([A-Z]{2})[ -]?\d{2}(?:[ -]?[A-Z0-9]{1,4}){0,8}[ -]?$/i

/** The IBAN-like head and groups that sit right before a position. */
export function ibanBefore(
  text: string,
  start: number,
): { head: string; country: string } | undefined {
  const before = ibanHeadBefore.exec(text.slice(Math.max(0, start - 45), start))
  return before ? { head: before[0], country: (before[1] ?? '').toUpperCase() } : undefined
}

/** True when the digits are the tail of an IBAN whose checksum failed, so the card pattern leaves it alone. */
const tailOfIban = (text: string, start: number, digits: string): boolean => {
  const before = ibanBefore(text, start)
  if (!before) return false
  const length = before.head.replace(/[ -]/g, '').length + digits.length
  return ibanLengths.get(before.country) === length
}

/** The groups of a digit run, as offsets in the text. */
function groupsOf(run: string, at: number): { start: number; end: number }[] {
  return [...run.matchAll(/\d+/g)].map((group) => ({
    start: at + group.index,
    end: at + group.index + group[0].length,
  }))
}

/**
 * The first card inside one digit run. Every window of 13 to 19 digits that starts and ends on a group edge is
 * tried with Luhn, longest first from each start, so a card followed by an expiry or a CVV ("4111 1111 1111 1111
 * 123") is still found. A run with no separators is one group, so a long plain number is never cut into a card.
 */
function cardIn(text: string, run: RegExpExecArray): { start: number; end: number } | undefined {
  const groups = groupsOf(run[0], run.index)
  for (const [first, opening] of groups.entries()) {
    const ends: number[] = []
    let count = 0
    for (const group of groups.slice(first, first + 19)) {
      count += group.end - group.start
      if (count > 19) break
      if (count >= 13) ends.unshift(group.end)
    }
    for (const end of ends) {
      const digits = digitsOf(text.slice(opening.start, end))
      if (luhn(digits) && !tailOfIban(text, opening.start, digits))
        return { start: opening.start, end }
    }
  }
  return undefined
}

/** Card numbers of 13 to 19 digits that pass the Luhn checksum. */
export const cardDetector: Detector = (text) =>
  findAll(text, [digitRun, 'other'], (match) => cardIn(text, match))
