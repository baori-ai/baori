import type { Io, Main } from './types.ts'

export type { Io, Main } from './types.ts'

const command = 'create'

/**
 * npm create baori is a thin door into baori create (I5, FR-26): it runs baori create with exactly the arguments
 * it was given, so there is one writer and both give the same project.
 */
export function createBaori(argv: readonly string[], io: Io, main: Main): Promise<number> {
  return main([command, ...argv], io)
}

/** Where baori's own CLI entry sits in the installed baori package. The bin imports it from there. */
export function cliEntry(): string {
  return new URL('cli/main.js', import.meta.resolve('baori')).href
}
