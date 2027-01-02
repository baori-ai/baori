/** What help says of one command. */
export interface HelpEntry {
  /** A few words on what the command does, for its line in the list. */
  readonly words: string
  /** What `baori <command> --help` prints, line by line. A usage a refusal prints is that same constant. */
  readonly usage: readonly string[]
  /** Why the list leaves the command out. Its own --help still answers. */
  readonly hidden?: string
}

/** Entries by the name of their command, in the order the list prints them. */
export type HelpEntries = readonly (readonly [string, HelpEntry])[]

/** A command the list shows. */
export const shown = (
  name: string,
  words: string,
  ...usage: string[]
): readonly [string, HelpEntry] => [name, { words, usage }]
