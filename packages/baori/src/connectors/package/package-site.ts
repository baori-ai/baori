import type { Connection } from '@baori/contract'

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
