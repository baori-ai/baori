/** Identifier detectors: order and account patterns, and national identity numbers. */
import { digitsOf, elevenTest, findAll } from './support.js'
import type { Detector } from './support.js'

const joiner = String.raw`(?:\s+(?:number|nummer|no|nr|id|is|ist|was|ref|reference)\b\.?)*[\s:#.-]{0,4}`
const keyed = (words: string): RegExp =>
  new RegExp(
    String.raw`\b(?:${words})\b${joiner}(?<id>#?(?=[A-Z0-9-]*\d)[A-Z0-9][A-Z0-9-]{3,})`,
    'gi',
  )

function enough(id: string): boolean {
  return id.length >= 5 && digitsOf(id).length >= 3
}

const idSpan = (match: RegExpExecArray) => {
  const id = match.groups?.id ?? ''
  if (!enough(id)) return undefined
  const end = match.index + match[0].length
  return { start: end - id.length, end }
}

const orderWords =
  'orders?|bestellingen|bestelling|bestelnummer|ordernummer|bestellung|bestellnummer|invoices?|factuur|factuurnummer|rechnung|rechnungsnummer'
const accountWords =
  'accounts?|accountnummer|customer|klant|klantnummer|kundennummer|kunde|konto|kontonummer|rekeningnummer|member|lidnummer'
const orderPrefixed = /(?<![\w])(?:ORDER|ORD|INV|BEST)[-_]?(?:\d+[-_])*\d{4,}(?!\w)/g
const accountPrefixed =
  /(?<![\w])(?:ACCOUNT|ACC|CUST|CST|KND|CLT|USER|USR)[-_]?(?:\d+[-_])*\d{4,}(?!\w)/g

/** Order and invoice numbers: after a keyword in English, Dutch or German, or with a prefix such as ORD-. */
export const orderDetector: Detector = (text) => [
  ...findAll(text, [keyed(orderWords), 'order_id'], idSpan),
  ...findAll(text, [orderPrefixed, 'order_id']),
]

/** Account and customer numbers, in the same two ways. */
export const accountDetector: Detector = (text) => [
  ...findAll(text, [keyed(accountWords), 'account_id'], idSpan),
  ...findAll(text, [accountPrefixed, 'account_id']),
]

const citizen = new RegExp(
  String.raw`\b(?:bsn|burgerservicenummer|sofinummer)\b${joiner}(?<id>\d[\d. ]{6,12}\d)(?!\d)`,
  'gi',
)
const taxId = new RegExp(
  String.raw`\b(?:steuer-?id|steueridentifikationsnummer|steuernummer|tax id|tin)\b${joiner}(?<id>\d[\d ]{8,14}\d)(?!\d)`,
  'gi',
)
const social = /(?<![\d-])(?!000|666|9\d\d)\d{3}-(?!00)\d{2}-(?!0000)\d{4}(?![\d-])/g

const tail = (match: RegExpExecArray, ok: (digits: string) => boolean) => {
  const id = match.groups?.id ?? ''
  const end = match.index + match[0].length
  return ok(digitsOf(id)) ? { start: end - id.length, end } : undefined
}

/** National identity numbers: Dutch citizen numbers (eleven test), German tax ids and American social security numbers. */
export const nationalDetector: Detector = (text) => [
  ...findAll(text, [citizen, 'national_id'], (match) => tail(match, elevenTest)),
  ...findAll(text, [taxId, 'national_id'], (match) =>
    tail(match, (digits) => digits.length === 11),
  ),
  ...findAll(text, [social, 'national_id']),
]
