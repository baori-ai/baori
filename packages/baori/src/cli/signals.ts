const stopSignals = ['SIGINT', 'SIGTERM', 'SIGHUP'] as const

/** The stop signals of one dev: SIGINT, SIGTERM and SIGHUP take one path. */
export interface Signals {
  readonly received: () => boolean
  readonly stopped: Promise<void>
  readonly abort: AbortSignal
  readonly within: (ms: number) => Promise<boolean>
  readonly dispose: () => void
}

/** Holds the signals from here on, so a second one during the stop finds the stop already running. */
export function watchSignals(): Signals {
  const stopping = new AbortController()
  const hear = (): void => {
    stopping.abort()
  }
  for (const name of stopSignals) process.on(name, hear)
  const stopped = new Promise<void>((resolve) => {
    stopping.signal.addEventListener('abort', () => {
      resolve()
    })
  })
  const received = (): boolean => stopping.signal.aborted
  return {
    received,
    stopped,
    abort: stopping.signal,
    within: async (ms) => {
      let timer: NodeJS.Timeout | undefined
      const late = new Promise<void>((resolve) => {
        timer = setTimeout(resolve, ms)
      })
      await Promise.race([stopped, late])
      clearTimeout(timer)
      return received()
    },
    dispose: () => {
      for (const name of stopSignals) process.off(name, hear)
    },
  }
}
