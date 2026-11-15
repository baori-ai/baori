import type { ConnectorMetadata, ConnectorTool } from '@baori/contract'

import { connectorBlockBad } from '../../errors/connectors/packages.js'
import type { Operation } from '../openapi/operations.js'
import { isObject } from '../openapi/schema.js'

type Request = NonNullable<ConnectorTool['request']>
type Declared = ConnectorMetadata['tools'][string]

/** The https origin of the first server an operation or its path names for itself, or nothing. */
export function operationServer(servers: unknown): string | undefined {
  const listed = Array.isArray(servers) ? (servers as unknown[]) : []
  const address = listed
    .map((server) => (isObject(server) ? server.url : undefined))
    .find((url): url is string => typeof url === 'string' && URL.canParse(url))
  if (address === undefined) return undefined
  const { protocol, origin } = new URL(address)
  return protocol === 'https:' ? origin.toLowerCase() : undefined
}

/** The host of each server an operation names for itself, for the suite's host check. */
export function operationHosts(operations: readonly Operation[]): string[] {
  const hosts = operations.flatMap((operation) => {
    const server = operationServer(operation.servers)
    return server === undefined ? [] : [new URL(server).hostname]
  })
  return [...new Set(hosts)].sort()
}

function senderOf(
  name: string,
  declared: Declared,
  operations: readonly Operation[],
): NonNullable<Request['message']>['sender'] {
  const sender = declared.message?.sender
  if (sender === undefined) return undefined
  const found = operations.find(({ shown }) => shown === sender.operation)
  const server = found === undefined ? undefined : operationServer(found.servers)
  if (found?.method !== 'GET' || server === undefined) {
    const why = `its message sender names the operation ${sender.operation}, which is not a GET with its own https server`
    throw connectorBlockBad(name, why)
  }
  return { address: `${server}${found.path}`, field: sender.field }
}

/** A package as its tools are made: its name, its block and the operations of its description. */
export interface Described {
  readonly pack: { readonly name: string; readonly block: ConnectorMetadata }
  readonly operations: readonly Operation[]
}

/**
 * The request of a package tool with the server its operation names, refused when the package
 * does not declare that host, and the message the guard writes or reads for a mail tool.
 */
export function withServer(
  { pack, operations }: Described,
  request: Request,
  [tool, declared]: readonly [string, Declared],
): Request {
  if (request.refused !== undefined) return request
  const operation = operations.find(({ shown }) => shown === declared.operation)
  const server = operationServer(operation?.servers)
  if (server !== undefined && !pack.block.hosts.includes(new URL(server).hostname)) {
    const why = `tool ${tool} names the server ${server}, whose host the package does not declare`
    throw connectorBlockBad(pack.name, why)
  }
  const message = declared.message
  const sender = senderOf(pack.name, declared, operations)
  return {
    ...request,
    ...(server !== undefined && { server }),
    ...(message !== undefined && {
      message: {
        kind: message.kind,
        field: message.field,
        ...(sender !== undefined && { sender }),
      },
    }),
  }
}
