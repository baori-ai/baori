/** Address detector: streets with a house number in English, Dutch and German, and Dutch postcodes. */
import { findAll } from './support.js'
import type { Detector } from './support.js'

const suffixes =
  'straat|laan|weg|plein|gracht|singel|kade|steeg|dijk|straße|strasse|allee|platz|gasse|damm|ufer'
const number = String.raw`\d{1,4}(?:-\d{1,4}|-?[A-Za-z](?![\p{L}\d]))?`
const continental = new RegExp(
  String.raw`(?<![\p{L}-])[\p{L}-]{2,}(?:${suffixes})\s+${number}(?![\d\p{L}])`,
  'giu',
)
const kinds =
  'Street|St|Road|Rd|Avenue|Ave|Lane|Ln|Drive|Dr|Boulevard|Blvd|Court|Ct|Way|Place|Close|Crescent|Terrace|Square'
const english = new RegExp(
  String.raw`(?<![\w])\d{1,5}[A-Za-z]?\s+(?:[A-Z][\p{L}'-]*\s+){1,3}(?:${kinds})\b`,
  'gu',
)
const postcode = /(?<![\p{L}\d])[1-9]\d{3}\s?(?!SA|SD|SS)[A-Z]{2}(?![\p{L}\d])/gu

/** Street addresses and Dutch postcodes. */
export const addressDetector: Detector = (text) => [
  ...findAll(text, [continental, 'address']),
  ...findAll(text, [english, 'address']),
  ...findAll(text, [postcode, 'address']),
]
