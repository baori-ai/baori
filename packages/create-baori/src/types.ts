/** Where the command runs and the one writer it prints through, as baori's CLI takes it. */
export interface Io {
  readonly cwd: string
  readonly out: (line: string) => void
  readonly err: (line: string) => void
}

/** baori's CLI entry: runs one command and gives its exit code. */
export type Main = (args: readonly string[], io: Io) => Promise<number>
