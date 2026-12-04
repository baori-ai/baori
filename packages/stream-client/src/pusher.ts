import {
  handTo,
  type Connection,
  type Driver,
  type Message,
  type Sink,
  type SocketFactory,
  type StreamEvent,
} from './types.ts'

/** A Pusher protocol app the runtime publishes a run on: Reverb, Pusher or Soketi. */
export interface PusherOptions {
  socket: SocketFactory
  /** The app's WebSocket address, such as wss://ws-mt1.pusher.com/app/<key>?protocol=7. */
  url: string
  runId: string
  /** Asks the runtime to sign a private channel subscription; the app secret never leaves the runtime. */
  auth: (socketId: string, channel: string) => Promise<string>
  /** Reads the events from a seq on that the channel did not carry, such as before the client subscribed. */
  replay?: (from: number) => Promise<StreamEvent[]>
  /** The app's activity timeout, 120 s by default, as pusher:connection_established names it. */
  activityTimeoutMs?: number
}

/** How long a Pusher protocol server waits for a pong before it closes a connection. */
export const pongTimeoutMs = 30_000

interface Wire {
  event: string
  channel?: string
  data?: unknown
}

function dataOf(wire: Wire): unknown {
  return typeof wire.data === 'string' ? JSON.parse(wire.data) : wire.data
}

/** The private channel of a run, as the runtime publishes it. */
export function channelOf(runId: string): string {
  return `private-run-${runId}`
}

/** Signs through the runtime's auth address, POST socket_id and channel_name, which checks run permission. */
export function runtimeAuth(
  endpoint: string,
  post: (url: string, init: RequestInit) => Promise<Response>,
): (socketId: string, channel: string) => Promise<string> {
  return async (socketId, channel) => {
    const body = new URLSearchParams({ socket_id: socketId, channel_name: channel })
    const answer = await post(endpoint, { method: 'POST', body })
    if (!answer.ok) {
      throw new Error(`the runtime refused the channel auth with ${String(answer.status)}`)
    }
    return ((await answer.json()) as { auth: string }).auth
  }
}

function hand(wire: Wire, sink: Sink, runId: string): void {
  const message = dataOf(wire) as Message
  handTo(sink, runId, wire.event === 'baori.heartbeat' ? 'heartbeat' : message)
}

/** The Pusher protocol driver: subscribe to the run's private channel with the runtime's auth, then replay. */
export function pusherDriver(options: PusherOptions): Driver {
  const channel = channelOf(options.runId)
  return {
    name: 'pusher',
    idleLimitMs: (options.activityTimeoutMs ?? 120_000) + pongTimeoutMs,
    open: (from: number, sink: Sink): Connection => {
      const socket = options.socket(options.url)
      const subscribe = async (socketId: string): Promise<void> => {
        const auth = await options.auth(socketId, channel)
        socket.send(JSON.stringify({ event: 'pusher:subscribe', data: { channel, auth } }))
      }
      socket.onmessage = (message) => {
        const wire = JSON.parse(String(message.data)) as Wire
        if (wire.event === 'pusher:connection_established') {
          const socketId = (dataOf(wire) as { socket_id: string }).socket_id
          void subscribe(socketId).catch(() => {
            socket.close()
          })
        } else if (wire.event === 'pusher:ping') {
          socket.send(JSON.stringify({ event: 'pusher:pong', data: {} }))
          sink.heartbeat()
        } else if (wire.event === 'pusher_internal:subscription_succeeded') {
          void options.replay?.(from).then((events) => {
            events.forEach(sink.event)
          })
        } else if (wire.channel === channel) {
          hand(wire, sink, options.runId)
        }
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
