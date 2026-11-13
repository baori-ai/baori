import {
  checkConnector,
  explain,
  type Connection,
  type Connections,
  type ConnectorMetadata,
} from '@baori/contract'

import type { Driver } from '../../connections/drivers.js'
import { connectorBlockBad } from '../../errors/connectors/packages.js'
import { dependencyNames, installed } from './package-reader.js'

const NAMED = /^(?:@baori\/connector-|@[a-z0-9][a-z0-9._-]*\/baori-connector-)([a-z][a-z0-9-]*)$/u

/** The driver id a package name gives when it names a connector package, or nothing. */
export function connectorDriverOf(name: string): string | undefined {
  return NAMED.exec(name)?.[1]
}

/**
 * Why the source ability of a block cannot be used: it names a tool the package does not hold,
 * or one that writes. A package with no source block has no problem here.
 */
export function sourceProblem(block: ConnectorMetadata): string | undefined {
  const { source } = block
  if (source === undefined) return undefined
  const bad = [source.changes.tool, source.read.tool].find(
    (tool) => block.tools[tool]?.access !== 'read',
  )
  return bad === undefined
    ? undefined
    : `its source names the tool ${bad}, which is not a read tool of the package`
}

/** A connector package a project depends on: where it is and what its baori block declares. */
export interface ConnectorPackage {
  readonly name: string
  readonly folder: string
  readonly block: ConnectorMetadata
}

function packageOf(root: string, name: string, driver: string): ConnectorPackage[] {
  const found = installed(root, name)
  const block = found?.manifest.baori
  if (found === undefined || block === undefined) return []
  const checked = checkConnector(block)
  if (!checked.ok) throw connectorBlockBad(name, explain(checked.problems.slice(0, 1)))
  if (checked.value.driver !== driver) {
    throw connectorBlockBad(name, `its driver is ${checked.value.driver}, not ${driver}`)
  }
  const unusable = sourceProblem(checked.value)
  if (unusable !== undefined) throw connectorBlockBad(name, unusable)
  return [{ name, folder: found.folder, block: checked.value }]
}

/**
 * The connector packages a project depends on, found by name, @baori/connector-<name> or
 * @<scope>/baori-connector-<name>, and read from each package.json only. A block the contract
 * refuses, or one whose driver is not the name of its package, stops the build.
 */
export function connectorPackages(root: string): ConnectorPackage[] {
  return dependencyNames(root).flatMap((name) => {
    const driver = connectorDriverOf(name)
    return driver === undefined ? [] : packageOf(root, name, driver)
  })
}

/** The setting a connection of a connector package reads its key through. */
export const packageKey = 'key'

/**
 * A connector package as the connections build knows it: one secret key setting, and no hosts line,
 * since its hosts come from the package and a connection cannot widen them.
 */
export function asPackageDriver(driver: string): Driver {
  return {
    name: driver,
    accepts: [packageKey],
    needs: [],
    hosts: false,
    secret: (setting) => setting === packageKey,
    fake: 'optional',
    connector: true,
  }
}

/**
 * The connections with the hosts of each connector package connection filled in: the hosts its
 * package declares and no other, since a connection cannot widen them.
 */
export function withPackageHosts(
  connections: Connections,
  packages: readonly ConnectorPackage[],
): Connections {
  const hosts = new Map(packages.map(({ block }) => [block.driver, [...block.hosts].sort()]))
  const filled = Object.entries(connections.connections).map(
    ([name, connection]): [string, Connection] => {
      const declared = hosts.get(connection.driver)
      return [name, declared === undefined ? connection : { ...connection, hosts: declared }]
    },
  )
  return { ...connections, connections: Object.fromEntries(filled) }
}
