/** Network detectors: IPv4 and IPv6 addresses. */
import { isIPv6 } from 'node:net'

import { findAll } from './support.js'
import type { Detector } from './support.js'

const octet = String.raw`(?:25[0-5]|2[0-4]\d|1\d\d|[1-9]?\d)`
const ipv4 = new RegExp(String.raw`(?<![\w.])(?:${octet}\.){3}${octet}(?![\w]|\.\d)`, 'g')
const ipv6 = /(?<![\w:])(?:[0-9a-f]{0,4}:){2,7}[0-9a-f]{0,4}(?![\w:])/gi

/** IPv4 and IPv6 addresses. */
export const ipDetector: Detector = (text) => [
  ...findAll(text, [ipv4, 'ip_address']),
  ...findAll(text, [ipv6, 'ip_address'], (match) =>
    isIPv6(match[0]) ? { start: match.index, end: match.index + match[0].length } : undefined,
  ),
]
