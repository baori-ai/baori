import { checkConnector, explain, type ConnectorMetadata } from '@baori/contract'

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
  const named = [
    source.changes.tool,
    source.read.tool,
    ...(source.read.export ? [source.read.export.tool] : []),
    ...(source.search ? [source.search.tool] : []),
  ]
  const bad = named.find((tool) => block.tools[tool]?.access !== 'read')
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

export {
  asPackageDriver,
  withPackageConnections as withPackageHosts,
} from './package-connection.js'
