export interface Clock {
  readonly now: () => number
  readonly every: (ms: number, work: () => void) => () => void
  readonly after: (ms: number, work: () => void) => () => void
}

export const realClock: Clock = {
  now: () => Date.now(),
  every: (ms, work) => {
    const timer = setInterval(work, ms)
    return () => {
      clearInterval(timer)
    }
  },
  after: (ms, work) => {
    const timer = setTimeout(work, ms)
    return () => {
      clearTimeout(timer)
    }
  },
}
