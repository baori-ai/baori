import { Ordered } from './ordered.ts'
import { finalTypes } from './types.ts'
import type { Connection, Driver, Sink, StreamEvent, Timers } from './types.ts'

/** What a client follows a run with. */
export interface ClientOptions {
  driver: Driver
  /** The first seq to show; 0 or 1 shows the run from its start. */
  from?: number
  onEvent: (event: StreamEvent) => void
  onText?: (batch: unknown) => void
  timers?: Timers
  /** How long to wait before reconnecting, 1 s when not given. */
  reconnectMs?: number
  /** How long an early event may wait for the gap before it to fill before the client resumes, 2 s by default. */
  gapMs?: number
}

const systemTimers: Timers = {
  setTimeout: (run, ms) => setTimeout(run, ms),
  clearTimeout: (handle) => {
    clearTimeout(handle as ReturnType<typeof setTimeout>)
  },
}

/**
 * StreamClient follows one run over a driver: it shows each event once in seq order, watches for a heartbeat within
 * the driver's idle limit, and on a quiet, closed or gapped stream reconnects and resumes from the last seq shown.
 */
export class StreamClient {
  private readonly ordered: Ordered
  private readonly timers: Timers
  private connection: Connection | undefined
  private watchdog: unknown
  private gapTimer: unknown
  private stopped = false
  private readonly options: ClientOptions

  constructor(options: ClientOptions) {
    this.options = options
    this.ordered = new Ordered(options.from ?? 0)
    this.timers = options.timers ?? systemTimers
  }

  /** The seq of the last event shown. */
  get lastSeq(): number {
    return this.ordered.last
  }

  /** Whether the client has stopped, by stop or because the run ended. */
  get done(): boolean {
    return this.stopped
  }

  start(): void {
    this.connect()
  }

  stop(): void {
    this.stopped = true
    this.timers.clearTimeout(this.watchdog)
    this.timers.clearTimeout(this.gapTimer)
    this.connection?.close()
  }

  private connect(): void {
    if (this.stopped) {
      return
    }
    this.connection = this.options.driver.open(this.ordered.last + 1, this.sink())
    this.arm()
  }

  private sink(): Sink {
    return {
      event: (event) => {
        this.arm()
        this.show(event)
      },
      text: (batch) => {
        this.arm()
        this.options.onText?.(batch)
      },
      heartbeat: () => {
        this.arm()
      },
      closed: () => {
        this.reconnect()
      },
    }
  }

  private show(event: StreamEvent): void {
    for (const due of this.ordered.push(event)) {
      this.options.onEvent(due)
      if (finalTypes.includes(due.type)) {
        this.stop()
        return
      }
    }
    this.timers.clearTimeout(this.gapTimer)
    if (this.ordered.gap) {
      this.gapTimer = this.timers.setTimeout(() => {
        this.reconnect()
      }, this.options.gapMs ?? 2000)
    }
  }

  private arm(): void {
    this.timers.clearTimeout(this.watchdog)
    this.watchdog = this.timers.setTimeout(() => {
      this.reconnect()
    }, this.options.driver.idleLimitMs)
  }

  private reconnect(): void {
    if (this.stopped) {
      return
    }
    this.timers.clearTimeout(this.watchdog)
    const old = this.connection
    this.connection = undefined
    old?.close()
    this.watchdog = this.timers.setTimeout(() => {
      this.connect()
    }, this.options.reconnectMs ?? 1000)
  }
}
