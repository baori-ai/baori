/** A failure the guard may read as what it says. On a write it means nothing happened. */
export class Stated extends Error {
  readonly retryable: boolean

  constructor(message: string, retryable: boolean) {
    super(message)
    this.retryable = retryable
  }
}

/** No usable answer: the body may have had an effect, so the guard treats the write as unknown. */
export class NoAnswer extends Error {}

const deepest = 4

/** Reads the permission model's denial from an error or its causes, fetch's included. */
export function isDenied(error: unknown, depth = 0): boolean {
  if (typeof error !== 'object' || error === null || depth > deepest) return false
  return (
    Reflect.get(error, 'code') === 'ERR_ACCESS_DENIED' ||
    isDenied(Reflect.get(error, 'cause'), depth + 1)
  )
}

export const messageOf = (error: unknown): string =>
  error instanceof Error ? error.message : String(error)

/** A denial, on any tool and a write included: on fakes the denied call sent nothing. */
export function deniedFailure(name: string, error: unknown): Stated {
  return new Stated(`${name} was denied (ERR_ACCESS_DENIED): ${messageOf(error)}`, false)
}
