import type { SocketLike, StreamEvent, Timers } from '../src/types.ts'

interface Due {
  at: number
  run: () => void
}

/** Timers a test moves by hand. */
export class FakeTimers implements Timers {
  now = 0
  private readonly due = new Map<number, Due>()
  private nextId = 1

  setTimeout(run: () => void, ms: number): unknown {
    const id = this.nextId
    this.nextId += 1
    this.due.set(id, { at: this.now + ms, run })
    return id
  }

  clearTimeout(handle: unknown): void {
    this.due.delete(handle as number)
  }

  /** Moves time on, running each timer that falls due in order. */
  advance(ms: number): void {
    const end = this.now + ms
    for (let next = this.earliest(end); next !== undefined; next = this.earliest(end)) {
      this.due.delete(next[0])
      this.now = next[1].at
      next[1].run()
    }
    this.now = end
  }

  private earliest(end: number): [number, Due] | undefined {
    const found = [...this.due.entries()].filter(([, due]) => due.at <= end)
    return found.sort((a, b) => a[1].at - b[1].at)[0]
  }
}

/** A WebSocket a test speaks for the server side of. */
export class FakeSocket implements SocketLike {
  sent: unknown[] = []
  closed = false
  onopen: (() => void) | null = null
  onmessage: ((message: { data: unknown }) => void) | null = null
  onclose: (() => void) | null = null

  readonly url: string

  constructor(url: string) {
    this.url = url
  }

  send(data: string): void {
    this.sent.push(JSON.parse(data))
  }

  close(): void {
    this.closed = true
  }

  /** The server says something. */
  say(message: unknown): void {
    this.onmessage?.({ data: JSON.stringify(message) })
  }

  /** The server closes the connection. */
  drop(): void {
    this.onclose?.()
  }
}

/** Lets every pending promise settle. */
export async function settle(): Promise<void> {
  for (let i = 0; i < 5; i += 1) {
    await new Promise((resolve) => setImmediate(resolve))
  }
}

/** The seqs of events shown. */
export function seqs(events: StreamEvent[]): number[] {
  return events.map((event) => event.seq)
}
