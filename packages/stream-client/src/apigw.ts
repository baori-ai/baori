import {
  handTo,
  type Connection,
  type Driver,
  type Message,
  type Sink,
  type SocketFactory,
} from './types.ts'

/** A run's subscribe ticket, signed by the runtime for a caller with permission on the run. */
export interface Ticket {
  runId: string
  expires: number
  ticket: string
}

/** An API Gateway WebSocket API the runtime posts a run to. */
export interface WebSocketOptions {
  socket: SocketFactory
  /** The API's address, such as wss://<api-id>.execute-api.<region>.amazonaws.com/<stage>. */
  url: string
  runId: string
  /** Asks the runtime for a fresh subscribe ticket. */
  ticket: () => Promise<Ticket>
}

/** API Gateway closes a connection idle for 10 minutes and every connection at 2 hours. */
export const websocketIdleLimitMs = 10 * 60 * 1000
export const websocketMaxAgeMs = 2 * 60 * 60 * 1000

/** Asks the runtime's ticket address, POST {runId}, which checks run permission. */
export function runtimeTicket(
  endpoint: string,
  runId: string,
  post: (url: string, init: RequestInit) => Promise<Response>,
): () => Promise<Ticket> {
  return async () => {
    const answer = await post(endpoint, { method: 'POST', body: JSON.stringify({ runId }) })
    if (!answer.ok) {
      throw new Error(`the runtime refused the ticket with ${String(answer.status)}`)
    }
    return (await answer.json()) as Ticket
  }
}

function hand(message: Message, sink: Sink, runId: string): void {
  handTo(sink, runId, message.type === 'heartbeat' ? 'heartbeat' : message)
}

/**
 * The API Gateway WebSocket driver: subscribe with a ticket and the seq to resume from; the runtime replays what was
 * missed, so a reconnect after the 2 hour limit shows no gap.
 */
export function websocketDriver(options: WebSocketOptions): Driver {
  return {
    name: 'apigateway-websocket',
    idleLimitMs: websocketIdleLimitMs,
    open: (from: number, sink: Sink): Connection => {
      const socket = options.socket(options.url)
      socket.onopen = () => {
        void options
          .ticket()
          .then((ticket) => {
            socket.send(JSON.stringify({ action: 'subscribe', ...ticket, from }))
          })
          .catch(() => {
            socket.close()
          })
      }
      socket.onmessage = (message) => {
        hand(JSON.parse(String(message.data)) as Message, sink, options.runId)
      }
      socket.onclose = sink.closed
      return {
        close: () => {
          socket.close()
        },
      }
    },
  }
}
