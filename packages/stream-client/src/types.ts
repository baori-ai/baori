/** A reference the runtime sends in place of an event body over 8192 bytes; its href serves the whole body. */
export interface Reference {
  href: string
  bytes: number
  sha256: string
  mediaType: string
}

/** One stored event of a run, numbered by the runtime's seq, which every driver keeps unchanged. */
export interface StreamEvent {
  run: string
  seq: number
  type: string
  body: unknown
}

/** Where a driver hands what arrives. Model text and heartbeats carry no seq. */
export interface Sink {
  event: (event: StreamEvent) => void
  text: (batch: unknown) => void
  heartbeat: () => void
  closed: () => void
}

/** An open connection of a driver. */
export interface Connection {
  close: () => void
}

/** A transport: it opens a run's stream from a seq on and says how long the stream may stay quiet. */
export interface Driver {
  readonly name: string
  readonly idleLimitMs: number
  open: (from: number, sink: Sink) => Connection
}

/** The timers the client waits on, so a test can move time by hand. */
export interface Timers {
  setTimeout: (run: () => void, ms: number) => unknown
  clearTimeout: (handle: unknown) => void
}

/** The part of a WebSocket the drivers use. */
export interface SocketLike {
  send: (data: string) => void
  close: () => void
  onopen: (() => void) | null
  onmessage: ((message: { data: unknown }) => void) | null
  onclose: (() => void) | null
}

/** Opens a WebSocket to an address. */
export type SocketFactory = (url: string) => SocketLike

/** The runtime's event types that end a run. */
export const finalTypes: readonly string[] = ['RUN_FINISHED', 'RUN_ERROR']

/** One message a broadcaster sends: a run's event when it carries a seq, model text when it does not. */
export interface Message {
  run: string
  seq?: number
  type: string
  body?: unknown
}

/** Hands one message to the sink: a heartbeat, model text, or the run's own event; another run's event is dropped. */
export function handTo(sink: Sink, runId: string, message: Message | 'heartbeat'): void {
  if (message === 'heartbeat') {
    sink.heartbeat()
  } else if (message.seq === undefined) {
    sink.text(message.body)
  } else if (message.run === runId) {
    sink.event({ run: runId, seq: message.seq, type: message.type, body: message.body })
  }
}
