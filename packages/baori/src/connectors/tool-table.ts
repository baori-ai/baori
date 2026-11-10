import type { ConnectorTool, ConnectorTools } from '@baori/contract'

import { toolUnknown } from '../errors/connectors/tools.js'

let table: ConnectorTools | undefined

/** Hands the compiled connector tools to this process: the build's sealed child and the worker's. */
export function setToolTable(tools: ConnectorTools | undefined): void {
  table = tools
}

/** The compiled connector tools this process was handed, or none. */
export function toolTable(): ConnectorTools | undefined {
  return table
}

/** One connector tool by its grant name. A name the table does not hold stops with a sentence. */
export function connectorTool(name: string): ConnectorTool {
  const known = table?.tools[name]
  if (known !== undefined) return known
  const [connection = ''] = name.split('/')
  const prefix = `${connection}/`
  const names = Object.keys(table?.tools ?? {}).filter((one) => one.startsWith(prefix))
  throw toolUnknown(name, connection, names)
}
