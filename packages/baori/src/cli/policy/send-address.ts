import { isIP } from 'node:net'

import { badFlag } from '../../errors/cli.js'
import { policySendInsecure } from '../../seams/errors.js'

export const sendUsage = 'baori policy:send --to https://<your runtime address>'

const loopbackName = (host: string): boolean => {
  const bare = host.replace(/^\[|\]$/gu, '')
  if (bare === 'localhost' || bare.endsWith('.localhost')) return true
  if (isIP(bare) === 4) return bare.startsWith('127.')
  return bare === '::1'
}

/** Names of the two services the laptop never sends a policy to: the person passes their own server. */
const notRuntimeLabels = new Set(['eliyce', 'egret'])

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
 * sign-in details, path, query or fragment; never an Eliyce or Egret host.
 */
export function runtimeOrigin(given: string): string {
  const url = parse(given)
  const loopback = loopbackName(url.hostname)
  const secure = url.protocol === 'https:' || (url.protocol === 'http:' && loopback)
  if (!secure) throw policySendInsecure(given.replace(/\/\/[^/@]*@/u, '//'))
  refuseExtras(url)
  if (!loopback && url.hostname.split('.').some((label) => notRuntimeLabels.has(label)))
    throw badFlag('--to must be your own runtime, not an Eliyce or Egret address', sendUsage)
  return url.origin
}
