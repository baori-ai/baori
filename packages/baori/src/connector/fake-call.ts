/** One tool of a package's fake. */
export type Fake = (input: unknown) => unknown

/** What one call of a fake gave: its answer, or what it threw. */
export interface Call {
  readonly output?: unknown
  readonly thrown?: string
}

/** Calls a fake once and keeps its answer or what it threw. */
export async function called(fake: Fake, input: unknown): Promise<Call> {
  try {
    return { output: await fake(input) }
  } catch (error) {
    return {
      thrown: error instanceof Error ? `${error.message}\n${String(error.stack)}` : String(error),
    }
  }
}
