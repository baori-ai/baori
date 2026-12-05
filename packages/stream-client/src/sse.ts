import type { Connection, Driver, Sink } from './types.ts'

/** Where the built-in SSE stream of a run is read. */
export interface SseOptions {
  /** The runtime's base address, such as https://agents.example.com. */
  base: string
  runId: string
  headers?: Record<string, string>
  fetch?: typeof fetch
}

/** The SSE heartbeat is every 5 minutes against a 10 minute idle limit. */
export const sseIdleLimitMs = 10 * 60 * 1000

interface Frame {
  id?: string
  data: string[]
  comment: boolean
}

function hand(frame: Frame, sink: Sink, runId: string): void {
  if (frame.comment && frame.data.length === 0) {
    sink.heartbeat()
    return
  }
  if (frame.data.length === 0) {
    return
  }
  const body = JSON.parse(frame.data.join('\n')) as { type?: string }
  if (frame.id === undefined) {
    sink.text(body)
    return
  }
  sink.event({ run: runId, seq: Number(frame.id), type: body.type ?? '', body })
}

/** Reads text/event-stream lines into frames, handing each to the sink at its blank line. */
export function parser(sink: Sink, runId: string): (line: string) => void {
  let frame: Frame = { data: [], comment: false }
  return (line) => {
    if (line === '') {
      hand(frame, sink, runId)
      frame = { data: [], comment: false }
    } else if (line.startsWith(':')) {
      frame.comment = true
    } else if (line.startsWith('id: ')) {
      frame.id = line.slice(4)
    } else if (line.startsWith('data: ')) {
      frame.data.push(line.slice(6))
    }
  }
}

async function pump(body: ReadableStream<Uint8Array>, line: (text: string) => void): Promise<void> {
  const decoder = new TextDecoder()
  const reader = body.getReader()
  let held = ''
  for (let read = await reader.read(); !read.done; read = await reader.read()) {
    held += decoder.decode(read.value, { stream: true })
    const lines = held.split('\n')
    held = lines.pop() ?? ''
    lines.forEach(line)
  }
}

/** The built-in SSE driver: GET /api/runs/{runId}/events?from=N, the runtime replaying from N then going live. */
export function sseDriver(options: SseOptions): Driver {
  const get = options.fetch ?? fetch
  return {
    name: 'sse',
    idleLimitMs: sseIdleLimitMs,
    open: (from: number, sink: Sink): Connection => {
      const abort = new AbortController()
      const url = `${options.base}/api/runs/${encodeURIComponent(options.runId)}/events?from=${String(from)}`
      const headers = { ...options.headers, accept: 'text/event-stream' }
      void get(url, { headers, signal: abort.signal })
        .then(async (answer) => {
          if (answer.ok && answer.body !== null) {
            await pump(answer.body, parser(sink, options.runId))
          }
        })
        .catch(() => undefined)
        .finally(() => {
          if (!abort.signal.aborted) {
            sink.closed()
          }
        })
      return {
        close: () => {
          abort.abort()
        },
      }
    },
  }
}
