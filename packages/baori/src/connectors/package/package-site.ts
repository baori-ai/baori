import type { Connection, ConnectorMetadata } from '@baori/contract'

import { badSetting } from '../../errors/config/connections.js'

/** The setting a connection of a package with a siteHost names its own host in. */
export const siteSetting = 'site'

const LABEL = /^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?$/u

/** The ending of a package whose each connection names its whole host. */
const ANY_ENDING = '.'

const NOT_PUBLIC = /(?:^|\.)(?:localhost|local|internal|home\.arpa|localdomain)$/u

function wholeHost(named: string): boolean {
  const labels = named.split('.')
  return (
    labels.length >= 2 &&
    labels.every((label) => LABEL.test(label)) &&
    /^[a-z][a-z-]*[a-z]$/u.test(labels.at(-1) ?? '') &&
    !NOT_PUBLIC.test(named)
  )
}

/** The host a connection names as its site, refused unless it fits its package's ending. */
export function siteHostOf(name: string, connection: Connection, ending: string): string {
  const site = connection.settings[siteSetting]
  const named = typeof site === 'string' ? site.toLowerCase() : ''
  if (ending === ANY_ENDING) {
    if (wholeHost(named)) return named
    throw badSetting(
      'config/connections.ts',
      name,
      "needs site: the store's own public host name, such as shop.example.com, with no scheme, path, port, address by number or local name",
    )
  }
  if (named.endsWith(ending) && LABEL.test(named.slice(0, -ending.length))) return named
  throw badSetting(
    'config/connections.ts',
    name,
    `needs site: one name of letters, digits and hyphens followed by ${ending}, such as acme${ending}, with no dot, slash, at sign or port before it`,
  )
}

/** The plain settings an AWS Signature Version 4 sign-in reads: the bucket's region and how it is addressed. */
export function sigv4Settings(block: ConnectorMetadata): string[] {
  return block.signIn?.kind === 'key' && block.signIn.sigv4 !== undefined
    ? ['region', 'addressing']
    : []
}

const REGION = /^[a-z0-9](?:[a-z0-9-]{0,30}[a-z0-9])?$/u

/**
 * Stops the build when a connection signed with AWS Signature Version 4 names no plain region, no
 * addressing of virtual or path, or a virtual site whose first label is not its bucket.
 */
export function requireSigV4(
  block: ConnectorMetadata,
  name: string,
  placed: { readonly settings: Connection['settings']; readonly site: string | undefined },
): void {
  if (sigv4Settings(block).length === 0) return
  const { settings, site } = placed
  const { region, addressing, account } = settings
  if (typeof region !== 'string' || !REGION.test(region)) {
    throw badSetting(
      'config/connections.ts',
      name,
      'needs region: the region its bucket is in, such as eu-west-1, in lowercase letters, digits and hyphens',
    )
  }
  if (addressing === 'path') return
  if (
    addressing === 'virtual' &&
    typeof account === 'string' &&
    site?.startsWith(`${account}.`) === true
  )
    return
  throw badSetting(
    'config/connections.ts',
    name,
    "needs addressing: virtual, with a site that starts with the bucket, such as my-bucket.s3.eu-west-1.amazonaws.com, or path, with the endpoint's own host as its site and the bucket as the first segment of every path",
  )
}
