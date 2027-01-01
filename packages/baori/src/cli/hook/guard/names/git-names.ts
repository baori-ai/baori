/**
 * Which words of a git command are files and which are branches, tags or other names, read as git itself reads them. A
 * word that can be both is a file while there is one: git then stops with "ambiguous argument" or takes the file.
 */

/** What is on the disk and in the index of git, asked for one word. */
export interface Files {
  readonly onDisk: (word: string) => boolean
  readonly inIndex: (word: string) => boolean
}

const set = (words: string): ReadonlySet<string> => new Set(words.split(' '))

/** Commands whose words are never files of the repository. */
const namesOnly = set(
  'push fetch pull branch tag merge rebase switch cherry-pick cherry revert remote merge-base describe name-rev show-ref for-each-ref update-ref symbolic-ref',
)
/** Commands that take names and then files, and stop when a word without "--" is neither a name nor on the disk. */
const namesThenFiles = set(
  'log diff show rev-list shortlog whatchanged reflog range-diff diff-tree diff-index difftool format-patch bisect blame annotate grep',
)
/** Commands that take one name at most, and then files. */
const oneName = set('checkout reset archive ls-tree')

/** The options of every command whose value is a file. */
const fileOption = /^(?:-o|-F|--file|--output|--output-directory|--exec)$/u
const textOption = /^(?:-[SG]|--(?:grep|author|committer|format|prefix))$/u
const textInOption = /^(?:-[SG].|--(?:branches|tags|remotes|glob|grep|author|committer|format)=)/u
/** Every option but those with a file or a command in the same word. */
const noFileInOption = /^(?!-F.|--(?:file|output|exec)=)/u
const newBranch = /^(?:-[qflm]*[bBtd]|--(?:orphan|track|detach)(?:=|$))/u
const ownOption = /^(?:-[Cc]|--git-dir|--work-tree|--namespace)$/u
const none = /(?!)/u

/** The path in <commit>:<path>, or nothing. */
const pathIn = (word: string): string[] =>
  word.includes(':') ? [word.slice(word.indexOf(':'))] : []

const maybeFile = (word: string, isFile: (word: string) => boolean): string[] =>
  /^:|[*?[\0]/u.test(word) || isFile(word) ? [word] : pathIn(word)

/** The place of the command of git in its words, past the options of git itself. */
export const verbAt = (args: readonly string[]): number =>
  args.findIndex((word, at) => !word.startsWith('-') && !ownOption.test(args[at - 1] ?? ''))

/** How a command is read. Without one of these, each of its words may be a file. */
interface Reading {
  /** The part of a word that may be a file; place counts the words that are no options. */
  readonly files: (word: string, place: number) => string[]
  /** An option whose next word is a name or a text. */
  readonly before: RegExp
  /** An option that holds a name or a text in the same word. */
  readonly within: RegExp
}

const every: Reading = { files: (word) => [word], before: none, within: none }
const names: Reading = { files: () => [], before: none, within: noFileInOption }
const text = { before: textOption, within: textInOption }

/** The commands that are read by their first word or by an option. */
function special(verb: string, rest: readonly string[]): Reading | undefined {
  const first = rest[0]
  if (verb === 'stash' && first === 'branch') return names
  if (verb === 'bisect' && first === 'run') return every
  if (verb === 'checkout' && rest.some((word) => newBranch.test(word))) return names
  if (verb === 'restore')
    return { ...every, before: /^(?:-s|--source)$/u, within: /^(?:-s.|--source=)/u }
  if (verb !== 'worktree' || first !== 'add') return undefined
  return {
    files: (word, place) => (place === 1 ? [word] : []),
    before: /^-[bB]$/u,
    within: /^-[bB]./u,
  }
}

function readingOf(verb: string, rest: readonly string[], files: Files): Reading {
  const own = special(verb, rest)
  if (own !== undefined) return own
  if (namesOnly.has(verb)) return names
  if (verb === 'rev-parse' || verb === 'cat-file') return { ...names, files: pathIn }
  if (!namesThenFiles.has(verb) && !oneName.has(verb)) return every
  if (rest.includes('--')) return { ...text, files: pathIn }
  if (namesThenFiles.has(verb)) return { ...text, files: (word) => maybeFile(word, files.onDisk) }
  // git checkout also takes back a file that is gone from the disk, when no branch has that name.
  const isFile = (word: string): boolean =>
    files.onDisk(word) || (verb === 'checkout' && files.inIndex(word))
  return { ...text, files: (word, place) => (place === 0 ? maybeFile(word, isFile) : [word]) }
}

/** The words of a git command that may be files. Every word after "--" and every value of an option for files is. */
export function filesOfGit(args: readonly string[], files: Files): readonly string[] {
  const at = verbAt(args)
  if (at === -1) return args
  const verb = args[at] ?? ''
  const rest = args.slice(at + 1)
  const end = rest.includes('--') ? rest.indexOf('--') : rest.length
  const reading = readingOf(verb, rest, files)
  let place = 0
  const found = rest.slice(0, end).flatMap((word, index) => {
    const before = rest[index - 1] ?? ''
    if (reading.before.test(before)) return []
    if (fileOption.test(before) || (verb === 'rebase' && before === '-x')) return [word]
    if (word.startsWith('-')) return reading.within.test(word) ? [] : [word]
    place += 1
    return reading.files(word, place - 1)
  })
  return [...args.slice(0, at), ...found, ...rest.slice(end)]
}
