/** JSON-RPC 2.0 over lines: one JSON message per line, answers in the same order, one line at most 1 MiB. */

export const errorCodes: Readonly<{
  parse: -32700
  invalidRequest: -32600
  methodNotFound: -32601
  invalidParams: -32602
  internal: -32603
}> = {
  parse: -32700,
  invalidRequest: -32600,
  methodNotFound: -32601,
  invalidParams: -32602,
  internal: -32603,
}

export const maxLineBytes: number = 1024 * 1024

export type RpcId = string | number | null

/** The stable code and next step a protocol error carries in its data, from the standard's error table. */
export interface RpcErrorData {
  readonly code: string
  readonly next_step: string
  readonly [more: string]: unknown
}

/** An error a method raises on purpose; its code, message and data go to the caller as they are. */
export class RpcError extends Error {
  readonly code: number
  readonly data: RpcErrorData | undefined
  constructor(code: number, message: string, data?: RpcErrorData) {
    super(message)
    this.name = 'RpcError'
    this.code = code
    this.data = data
  }
}

export type Method = (params: unknown) => unknown

const frame = (id: RpcId, body: Record<string, unknown>): string =>
  JSON.stringify({ jsonrpc: '2.0', id, ...body })

/** An error frame for a request that could not be read. */
export const errorFrame = (id: RpcId, code: number, message: string): string =>
  frame(id, { error: { code, message } })

/** The error frame of a method that refused on purpose, with its stable code and next step when it has them. */
const refusalFrame = (id: RpcId, error: RpcError): string =>
  frame(id, {
    error: {
      code: error.code,
      message: error.message,
      ...(error.data === undefined ? {} : { data: error.data }),
    },
  })

const isObject = (value: unknown): value is Record<string, unknown> =>
  typeof value === 'object' && value !== null && !Array.isArray(value)

const isId = (value: unknown): value is string | number =>
  typeof value === 'string' || (typeof value === 'number' && Number.isFinite(value))

interface Call {
  readonly id: RpcId | undefined
  readonly method: string
  readonly params: unknown
}

/** One input line as a call, or the error frame that refuses it. */
function callOf(line: string): Call | string {
  let message: unknown
  try {
    message = JSON.parse(line)
  } catch {
    return errorFrame(null, errorCodes.parse, 'That is not valid JSON.')
  }
  if (!isObject(message) || message.jsonrpc !== '2.0' || typeof message.method !== 'string')
    return errorFrame(null, errorCodes.invalidRequest, 'That is not a JSON-RPC 2.0 request.')
  const hasId = 'id' in message
  if (hasId && !isId(message.id))
    return errorFrame(null, errorCodes.invalidRequest, 'The request id must be a string or number.')
  return {
    id: hasId ? (message.id as RpcId) : undefined,
    method: message.method,
    params: message.params,
  }
}

/** The frame to write for one input line, or nothing for a notification. */
export async function answerLine(
  line: string,
  methods: ReadonlyMap<string, Method>,
): Promise<string | undefined> {
  const call = callOf(line)
  if (typeof call === 'string') return call
  const { id } = call
  const method = methods.get(call.method)
  try {
    if (method === undefined)
      throw new RpcError(errorCodes.methodNotFound, 'There is no such method.')
    const result = await method(call.params)
    return id === undefined ? undefined : frame(id, { result })
  } catch (error) {
    if (id === undefined) return undefined
    if (error instanceof RpcError) return refusalFrame(id, error)
    return errorFrame(id, errorCodes.internal, 'Something went wrong inside the server.')
  }
}

/** Cuts a stream into lines. A line over the cap is dropped whole and reported once, never buffered. */
export class LineSplitter {
  private pending = ''
  private size = 0
  private skipping = false
  private readonly onLine: (line: string) => void
  private readonly onTooLong: () => void

  constructor(onLine: (line: string) => void, onTooLong: () => void) {
    this.onLine = onLine
    this.onTooLong = onTooLong
  }

  push(chunk: string): void {
    let rest = chunk
    for (;;) {
      const end = rest.indexOf('\n')
      const piece = end === -1 ? rest : rest.slice(0, end)
      this.take(piece)
      if (end === -1) return
      this.finish()
      rest = rest.slice(end + 1)
    }
  }

  /** The input ended: a last line with no newline still counts. */
  end(): void {
    if (this.size > 0 || this.skipping) this.finish()
  }

  private take(piece: string): void {
    if (this.skipping) return
    this.size += Buffer.byteLength(piece)
    if (this.size > maxLineBytes) {
      this.skipping = true
      this.pending = ''
      this.onTooLong()
      return
    }
    this.pending += piece
  }

  private finish(): void {
    const line = this.pending.trim()
    const skipped = this.skipping
    this.pending = ''
    this.size = 0
    this.skipping = false
    if (!skipped && line !== '') this.onLine(line)
  }
}
