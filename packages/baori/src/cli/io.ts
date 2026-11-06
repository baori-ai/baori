/** Where a command runs and the one writer it prints through. */
export interface Io {
  readonly cwd: string
  readonly out: (line: string) => void
  readonly err: (line: string) => void
}
