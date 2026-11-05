import { isIP } from 'node:net'

const v4Loopback = /^127\.\d{1,3}\.\d{1,3}\.\d{1,3}$/
const mapped = /^::ffff:/i

function isLoopbackAddress(address: string): boolean {
  if (isIP(address) === 4) return v4Loopback.test(address)
  if (isIP(address) !== 6) return false
  return address === '::1' || v4Loopback.test(address.replace(mapped, ''))
}

/** Whether a host is a parsed loopback address or the name localhost, and nothing else. */
export function isLocalHost(host: string): boolean {
  return host === 'localhost' || isLoopbackAddress(host)
}

/** Whether a Host header names this machine. */
export function isLocalHostHeader(header: string | undefined): boolean {
  if (header === undefined || !URL.canParse(`http://${header}`)) return false
  const { hostname } = new URL(`http://${header}`)
  return isLocalHost(hostname.replace(/^\[|\]$/g, ''))
}

/** A host as a URL writes it. */
export const urlHost = (host: string): string => (host.includes(':') ? `[${host}]` : host)
