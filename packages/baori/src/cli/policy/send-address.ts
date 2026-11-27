import { isIP } from 'node:net'
import { parseArgs } from 'node:util'

import { badFlag } from '../../errors/cli.js'
import { policySendInsecure } from '../../seams/errors.js'

export const sendUsage = 'baori policy:send --to https://<your runtime address>'

/** The bare host, without the brackets of an IPv6 address. */
const bareOf = (host: string): string => host.replace(/^\[|\]$/gu, '')

/**
 * A loopback address: localhost itself, 127.0.0.0/8 or ::1. A name under .localhost is not one, since Node resolves
 * it through DNS like any other name.
 */
const loopbackName = (host: string): boolean => {
  const bare = bareOf(host)
  if (bare === 'localhost') return true
  if (isIP(bare) === 4) return bare.startsWith('127.')
  return bare === '::1'
}

/**
 * Hosts the laptop never sends a policy to: any name holding eliyce or egret (eliyce-cloud.com, egretapp.io) and
 * baori.ai, the schema domain. The person passes their own runtime.
 */
const notRuntime = (host: string): boolean =>
  /eliyce|egret/iu.test(host) || host === 'baori.ai' || host.endsWith('.baori.ai')

const parse = (given: string): URL => {
  try {
    return new URL(given)
  } catch {
    throw badFlag('--to is not an address', sendUsage)
  }
}

/** Refuses an address that carries sign-in details, a path, a query or a fragment. */
function refuseExtras(url: URL): void {
  if (url.username !== '' || url.password !== '')
    throw badFlag('--to must not carry a user name or password', sendUsage)
  const rootPath = url.pathname === '/' || url.pathname === ''
  if (!rootPath || url.search !== '' || url.hash !== '')
    throw badFlag('--to is the runtime address only, with no path or query', sendUsage)
}

/**
 * The origin of the runtime the policy goes to. https only, except a loopback address for a local test; no
 * sign-in details, path, query or fragment; never an Eliyce, Egret or Baori host, and a host name, not an IP.
 */
export function runtimeOrigin(given: string): string {
  const url = parse(given)
  const loopback = loopbackName(url.hostname)
  const secure = url.protocol === 'https:' || (url.protocol === 'http:' && loopback)
  if (!secure) throw policySendInsecure(given.replace(/\/\/[^/@]*@/u, '//'))
  refuseExtras(url)
  if (loopback) return url.origin
  if (notRuntime(url.hostname.toLowerCase()))
    throw badFlag('--to must be your own runtime, not an Eliyce, Egret or Baori address', sendUsage)
  if (isIP(bareOf(url.hostname)) !== 0)
    throw badFlag(
      '--to names your runtime by its host name, whose certificate https checks, not by an IP address',
      sendUsage,
    )
  return url.origin
}

/** Reads the one flag of a policy command, the runtime address in --to, and nothing else. */
export function toFlagOf(args: readonly string[], command: string, usage: string): string {
  let values: { to?: string | boolean | undefined }
  try {
    values = parseArgs({
      args: [...args],
      options: { to: { type: 'string' } },
      strict: true,
      allowPositionals: false,
    }).values
  } catch (error) {
    throw badFlag((error as Error).message.replace(/\.$/u, ''), usage)
  }
  if (typeof values.to !== 'string') throw badFlag(`${command} needs --to`, usage)
  return values.to
}
