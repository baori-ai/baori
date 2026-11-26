/** The words the person reads: what was found by kind and count, and exactly what to rewrite. Never the found text. */
import type { ScanKind, ScanResult } from '../seams/scrub.js'

/** The one question about names, asked once. */
export const namesQuestion = 'Any real names in there? Replace them with made-up ones.'

const labels: Record<ScanKind, readonly [string, string, string]> = {
  name: ['name', 'names', 'a made-up name'],
  email: ['email address', 'email addresses', 'a made-up one such as someone@example.com'],
  phone: ['phone number', 'phone numbers', 'a made-up one such as 555-0100'],
  address: ['street address', 'street addresses', 'a made-up street and house number'],
  account_id: ['account number', 'account numbers', 'a made-up number'],
  order_id: ['order number', 'order numbers', 'a made-up number'],
  iban: ['bank account number (IBAN)', 'bank account numbers (IBAN)', 'a made-up number'],
  national_id: ['identity number', 'identity numbers', 'a made-up number'],
  ip_address: ['IP address', 'IP addresses', 'a made-up one such as 192.0.2.1'],
  date: ['date', 'dates', 'a different date'],
  amount_unique: ['unusual amount', 'unusual amounts', 'a round amount'],
  other: ['card or long number', 'card or long numbers', 'a made-up number'],
}

const join = (parts: readonly string[]): string =>
  parts.length < 2 ? (parts[0] ?? '') : `${parts.slice(0, -1).join(', ')} and ${parts.at(-1) ?? ''}`

/** What a scan found, in words: "2 email addresses and 1 phone number". */
export function foundIn(result: ScanResult): string {
  return join(
    result.kinds.map(({ kind, count }) => `${String(count)} ${labels[kind][count === 1 ? 0 : 1]}`),
  )
}

/** The block copy: names each kind and count, says what to rewrite, and holds none of the found text. */
export function blockCopy(result: ScanResult): string {
  const rewrite = result.kinds.map(({ kind }) => `each ${labels[kind][0]} with ${labels[kind][2]}`)
  return (
    `I stopped that message before it went anywhere, because it holds ${foundIn(result)}. ` +
    `Please rewrite it: replace ${join(rewrite)}. Then send it again.`
  )
}
