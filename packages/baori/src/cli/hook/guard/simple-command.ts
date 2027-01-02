/** One simple command: its words with the quotes taken off, and what was written into it. */
export interface SimpleCommand {
  readonly words: string[]
  /** The files it reads from or writes to with < and >. */
  readonly targets: string[]
  /** The bodies of its here-documents. */
  readonly documents: string[]
  /** Commands with the same number stand in one pipeline. */
  readonly pipeline: number
  /** True when its output becomes words of another command. */
  readonly substituted: boolean
}

/** The values of the variables a caller knows. */
export type Known = Readonly<Record<string, string>>
