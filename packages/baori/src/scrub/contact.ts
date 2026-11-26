/** Contact detectors: email addresses and phone numbers, international and national. */
import { ibanBefore } from './bank.js'
import { digitsOf, findAll } from './support.js'
import type { Detector } from './support.js'

const email =
  /(?<![\p{L}\p{N}._%+-])[\p{L}\p{N}._%+-]+@[\p{L}\p{N}-]+(?:\.[\p{L}\p{N}-]+)*\.\p{L}{2,}/gu

/** Email addresses, international (IDN) ones included. */
export const emailDetector: Detector = (text) => findAll(text, [email, 'email'])

const international = /(?<![\w+])(?:\+|00)\d(?:[ ()./-]{0,2}\d){7,14}/g
const national = /(?<![\w+./-])0\d(?:[ ./-]?\d){7,11}(?!\d)/g
const american = /(?<![\w.+-])(?:\(\d{3}\)[ ]?|\d{3}[ .-])\d{3}[ .-]\d{4}(?!\d)/g

const within = (text: string, low: number, high: number) => (match: RegExpExecArray) => {
  const count = digitsOf(match[0]).length
  if (count < low || count > high || ibanBefore(text, match.index)) return undefined
  return { start: match.index, end: match.index + match[0].length }
}

/** Phone numbers: with a country prefix, national with a leading zero (Dutch, German) and American. */
export const phoneDetector: Detector = (text) => [
  ...findAll(text, [international, 'phone'], within(text, 8, 15)),
  ...findAll(text, [national, 'phone'], within(text, 9, 12)),
  ...findAll(text, [american, 'phone'], within(text, 10, 10)),
]
