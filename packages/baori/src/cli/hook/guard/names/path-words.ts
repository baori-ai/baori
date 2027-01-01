/** The words of a command that may be paths: not what it looks for or leaves out, a message, a branch or a label. */
import { type Program, programOf } from '../programs.js'
import { searchOf } from '../search/searches.js'
import type { SimpleCommand } from '../simple-command.js'
import { type Files, filesOfGit, verbAt } from './git-names.js'

/** The commands of git that take a message. */
const messages = new Set(['commit', 'notes', 'stash'])
const message = /^(?:-[a-z]*m|--message|--body|--title|-b|-t)(?:=|$)/u
const leftOut = /^--(?:exclude|ignore)[\w-]*$/u

/** An option whose value is a name, before the word at a place or in the word itself. */
const byOption =
  (option: RegExp) =>
  (args: readonly string[], at: number): boolean =>
    option.test(args[at - 1] ?? '') || option.test(args[at]?.split('=')[0] ?? '')

const ofGh = byOption(
  /^(?:-[lHBrS]|--(?:branch|label|add-label|remove-label|head|base|ref|search|name))$/u,
)
const ofCluster = byOption(/^(?:-[nl]|--(?:namespace|selector))$/u)
const folderOrFile = /^(?:-[CdfIoW]|--(?:directory|file|makefile|include-dir|justfile|old-file))$/u

type IsName = (args: readonly string[], at: number) => boolean

const script: IsName = (args, at) => /^(?:run|run-script)$/u.test(args[at - 1] ?? '')
/** A target of make: a bare word, as one with a slash is a file to make. */
const target: IsName = (args, at) =>
  !/^-|[/=]/u.test(args[at] ?? '') && !folderOrFile.test(args[at - 1] ?? '')

/** The programs that take names, such as a message, a branch, a label, a namespace or a script, and how to tell them. */
const namesOf = new Map<string, IsName>([
  ...['npm', 'pnpm', 'yarn', 'bun'].map((name) => [name, script] as const),
  ...['make', 'gmake', 'just'].map((name) => [name, target] as const),
  ...['kubectl', 'helm'].map((name) => [name, ofCluster] as const),
  ['pytest', byOption(/^-[km]$/u)],
  ['git', (args, at) => messages.has(args[verbAt(args)] ?? '') && message.test(args[at - 1] ?? '')],
  [
    'gh',
    (args, at) =>
      message.test(args[at - 1] ?? '') ||
      (at === 2 && /^(?:pr|label) [^-]/u.test(`${args[0] ?? ''} ${args[2] ?? ''}`)) ||
      ofGh(args, at),
  ],
])

/** Whether a word is left out of the command or is a name or a text, by what stands before it. */
function isNoPath({ name, args }: Program, at: number): boolean {
  const word = args[at] ?? ''
  if (word.startsWith('!') || byOption(leftOut)(args, at)) return true
  return namesOf.get(name)?.(args, at) === true
}

/** The words of a git search that may be files; its words before "--" can be branches too. */
function searched(paths: readonly string[], { name, args }: Program, files: Files): string[] {
  const given = paths.filter((word) => !word.startsWith('!'))
  if (name !== 'git') return given
  const dash = args.indexOf('--')
  const after = dash === -1 ? [] : args.slice(dash + 1)
  const names = given.filter((word) => !after.includes(word))
  return [...filesOfGit(['grep', ...names, ...(dash === -1 ? [] : ['--'])], files), ...after]
}

export function pathWords(
  command: SimpleCommand,
  line: readonly SimpleCommand[],
  files: Files,
): readonly string[] {
  const program = programOf(command.words)
  const search = searchOf(command, line)
  if (search !== undefined) return searched(search.paths, program, files)
  const { name, args } = program
  if (name === 'cd' || name === 'pushd') return args
  const before = command.words.slice(0, command.words.length - args.length)
  const kept = args.filter((_word, at) => !isNoPath(program, at))
  return [...before, ...(name === 'git' ? filesOfGit(kept, files) : kept)]
}
