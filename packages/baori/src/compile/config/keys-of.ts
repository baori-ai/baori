import type { Connections } from '@baori/contract'

import type { KeyOwners } from './child-main.js'

/** Every env key named in config/ and who reads it: connection names, or the config file. */
export function keysOf(connections: Connections, others: readonly [string, string][]): KeyOwners[] {
  const owners = new Map<string, Set<string>>()
  const own = (key: string, owner: string): void => {
    owners.set(key, (owners.get(key) ?? new Set()).add(owner))
  }
  for (const [name, connection] of Object.entries(connections.connections)) {
    connection.env.forEach(({ key }) => {
      own(key, name)
    })
  }
  others.forEach(([key, file]) => {
    own(key, file)
  })
  return [...owners.keys()]
    .sort()
    .map((key) => ({ key, owners: [...(owners.get(key) ?? [])].sort() }))
}
