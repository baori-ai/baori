/**
 * Network detectors: IPv4 and IPv6 addresses. Loopback and unspecified addresses (127.0.0.0/8, 0.0.0.0, ::1, ::)
 * are everyday text on a coding agent and name no person, so they are left alone, as are dotted version numbers
 * ("upgrade to 1.2.3.4", "v1.2.3.4") and the "::" of Haskell types, C++ and Rust paths.
 */
import { isIPv6 } from 'node:net'

import { findAll } from './support.js'
import type { Detector } from './support.js'

const octet = String.raw`(?:25[0-5]|2[0-4]\d|1\d\d|[1-9]?\d)`
const ipv4 = new RegExp(String.raw`(?<![\w.])(?:${octet}\.){3}${octet}(?![\w]|\.\d)`, 'g')
const ipv6 = /(?<![\w:])(?:[0-9a-f]{0,4}:){2,7}[0-9a-f]{0,4}(?![\w:])/gi

/** Words right before a dotted number that make it a version, not an address. */
const versionBefore =
  /(?:\b(?:version|versie|release|upgrade(?:d)? to|update(?:d)? to|bump(?:ed)? to|downgrade(?:d)? to|tag|v)\s*|@)$/i

const isLoopbackOrUnspecified4 = (address: string): boolean =>
  address.startsWith('127.') || address === '0.0.0.0'

/** The IPv6 addresses that name no machine outside this one: unspecified, loopback and their long spellings. */
function isLoopbackOrUnspecified6(address: string): boolean {
  const groups = address.split(':').filter((group) => group !== '')
  return (
    groups.every((group) => /^0+$/u.test(group)) ||
    (groups.slice(0, -1).every((group) => /^0+$/u.test(group)) &&
      /^0*1$/u.test(groups.at(-1) ?? ''))
  )
}

const span = (match: RegExpExecArray) => ({
  start: match.index,
  end: match.index + match[0].length,
})

/** IPv4 and IPv6 addresses that could name a machine outside the laptop. */
export const ipDetector: Detector = (text) => [
  ...findAll(text, [ipv4, 'ip_address'], (match) =>
    isLoopbackOrUnspecified4(match[0]) ||
    versionBefore.test(text.slice(Math.max(0, match.index - 24), match.index))
      ? undefined
      : span(match),
  ),
  ...findAll(text, [ipv6, 'ip_address'], (match) =>
    isIPv6(match[0]) && /\d/u.test(match[0]) && !isLoopbackOrUnspecified6(match[0])
      ? span(match)
      : undefined,
  ),
]
