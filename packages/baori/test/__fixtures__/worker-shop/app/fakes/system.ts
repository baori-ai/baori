const effects = new Map<string, number>()
let release: () => void = () => undefined

/** A fake payment system: an operation takes effect once, however often it is sent. */
export const system = {
  pay(operationId: string): number {
    effects.set(operationId, (effects.get(operationId) ?? 0) + 1)
    return effects.size
  },
  has(operationId: string): boolean {
    return effects.has(operationId)
  },
}

/** A latch a test holds a tool on. */
export const latch = {
  held: (): Promise<void> =>
    new Promise((resolve) => {
      release = resolve
    }),
  release: (): void => {
    release()
  },
}
