/** What the readers of a search command share: its options, its paths and the same search by git. */
import type { Option, Parsed } from '../programs.js'

/** One search: the words that name files or folders, and, when it reads files git ignores, how. */
export interface Search {
  /** The words of the command that are paths and not the words to look for. */
  readonly paths: readonly string[]
  /** Set when the search reads ignored files below the folders it starts in. */
  readonly ignored?: {
    readonly starts: readonly string[]
    /** When given, only files these globs take in come back; else no file is skipped. */
    readonly globs?: readonly string[]
    /** The same search in a form that skips ignored files, such as the saved case given here in each way to write it. */
    readonly safe: (files: readonly string[]) => readonly string[]
  }
}

export const set = (words: string): ReadonlySet<string> => new Set(words.split(' '))

/** The options that grep, ripgrep, ag and git grep all give a value. */
export const valuedByAll = 'e f m A B C regexp file max-count after-context before-context context'

export const has = ({ options }: Parsed, names: string): boolean =>
  options.some(({ name }) => set(names).has(name))

export const valuesOf = ({ options }: Parsed, names: string): string[] =>
  options.filter(({ name }) => set(names).has(name)).map(({ value }) => value ?? '')

/** The words that are paths: what a search looks for stands in its first other word, unless an option gave it. */
export const pathsOf = (read: Parsed): readonly string[] =>
  has(read, 'e f regexp file files') ? read.rest : read.rest.slice(1)

export const startsOf = (paths: readonly string[]): readonly string[] =>
  paths.length === 0 ? ['.'] : paths

/** Every path a search names, also in an option, but for what it looks for and what it leaves out. */
export const named = (read: Parsed): string[] => [
  ...pathsOf(read),
  ...read.options
    .filter(({ name }) => !/^(?:e|regexp|exclude.*|ignore.*)$/u.test(name))
    .map(({ value }) => value ?? ''),
]

/** An option as it is written in a command. */
export const written = ({ name, value }: Option): string[] => {
  if (name.length > 1) return [value === undefined ? `--${name}` : `--${name}=${value}`]
  return value === undefined ? [`-${name}`] : [`-${name}`, value]
}

const shared = set(
  `i v w x n l L c o h H E G F P ${valuedByAll} ignore-case word-regexp line-number`,
)

/** The folders a search starts in and the file names it takes, as pathspecs of git, where a star crosses a slash. */
const filesOf = (starts: readonly string[], names: readonly string[]): string[] => {
  const given =
    names.length === 0
      ? starts.filter((start) => start !== '.')
      : startsOf(starts).flatMap((start) =>
          names.map((name) => (start === '.' ? name : `${start.replace(/\/$/u, '')}/${name}`)),
        )
  return given.length === 0 ? [] : ['--', ...given]
}

/** git grep over the files git does not ignore, tracked or not, with the options it reads as grep does. */
export function gitGrep(read: Parsed): string[] {
  const kept = read.options.filter(({ name }) => shared.has(name)).flatMap(written)
  const paths = pathsOf(read)
  const looked = read.rest.slice(0, read.rest.length - paths.length)
  const files = filesOf(paths, valuesOf(read, 'include'))
  return ['git', 'grep', '--untracked', ...kept, ...looked, ...files]
}

/** The files git does not ignore, tracked or not. */
export const gitFiles = (starts: readonly string[], names: readonly string[]): string[] => [
  ...['git', 'ls-files', '-co', '--exclude-standard'],
  ...filesOf(starts, names),
]
