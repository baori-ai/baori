import type { ConnectorMetadata, ConnectorTool } from '@baori/contract'

type Request = NonNullable<ConnectorTool['request']>
type Declared = ConnectorMetadata['tools'][string]

type Key = NonNullable<Request['idempotency']>

function keyOf(idempotency: Declared['idempotency']): Key | undefined {
  if (idempotency?.accepted !== true) return undefined
  if (idempotency.header !== undefined) return { header: idempotency.header }
  if (idempotency.field === undefined) return undefined
  const { field, alphabet, duplicate } = idempotency
  return {
    field,
    ...(alphabet !== undefined && { alphabet }),
    ...(duplicate !== undefined && { duplicate }),
  }
}

/**
 * The request block of a package tool: its operation's, sent in the package's encoding, with the
 * idempotency header or field a write declares it accepts and the answer the tool names a stated
 * failure. A tool with no mechanism leaves it out.
 */
export function packageRequest(
  made: Request | undefined,
  block: ConnectorMetadata,
  declared: Declared,
): Request {
  const base: Request = made ?? {}
  if (base.refused !== undefined) return base
  const { idempotency, failed } = declared
  const key = keyOf(idempotency)
  return {
    ...base,
    ...(base.body !== 'none' && block.encoding !== undefined && { encoding: block.encoding }),
    ...(key !== undefined && { idempotency: key }),
    ...(failed !== undefined && { failed: { ...failed } }),
  }
}
