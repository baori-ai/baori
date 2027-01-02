/**
 * The searches that also read files git ignores, and the same search in a form that skips them. This is a short list
 * kept by hand: a program or an option that is not in it passes, and a miss leaves no record.
 */
import { findSearch } from './find-search.js'
import { ignoreGlob, takesIn } from '../ignore-glob.js'
import { parsed, type Program, programOf } from '../programs.js'
import {
  gitGrep,
  has,
  named,
  pathsOf,
  type Search,
  set,
  startsOf,
  valuedByAll,
  valuesOf,
  written,
} from './search-parts.js'
import type { SimpleCommand } from '../simple-command.js'

const grepValued = set(
  `${valuedByAll} d D directories devices label include exclude exclude-dir exclude-from binary-files`,
)
const rgValued = set(
  `${valuedByAll} E M T g j r t d glob iglob type type-not max-depth max-columns max-filesize ignore-file encoding engine sort sortr threads replace pre pre-glob color colors`,
)
const agValued = set(`${valuedByAll} G p depth ignore ignore-dir path-to-ignore pager workers type`)

function grepSearch({ name, args }: Program): Search {
  const read = parsed(args, grepValued)
  const recursive =
    ['rgrep', 'ug'].includes(name) ||
    has(read, 'r R recursive dereference-recursive') ||
    valuesOf(read, 'd directories').includes('recurse')
  const leftOut = valuesOf(read, 'exclude-dir').map((one) => ignoreGlob(one.replace(/\/+$/u, '')))
  const skipsCases = leftOut.some((glob) => glob.test('.baori') || glob.test('cases'))
  if (!recursive || skipsCases || has(read, 'ignore-files')) return { paths: named(read) }
  const ignored = { starts: startsOf(pathsOf(read)), safe: () => gitGrep(read) }
  return { paths: named(read), ignored }
}

const unrestricted = 'u unrestricted no-ignore no-ignore-vcs'

function ripgrepSearch({ args }: Program): Search {
  const read = parsed(args, rgValued)
  const globs = valuesOf(read, 'g glob iglob')
  const everything = has(read, unrestricted)
  if (!everything && globs.length === 0) return { paths: named(read) }
  const safe = (files: readonly string[]): string[] => {
    const kept = read.options.filter(
      ({ name, value }) =>
        !set(unrestricted).has(name) && !files.some((file) => takesIn(value ?? '', file)),
    )
    return ['rg', ...kept.flatMap(written), ...read.rest]
  }
  const starts = startsOf(pathsOf(read))
  return { paths: named(read), ignored: everything ? { starts, safe } : { starts, globs, safe } }
}

/** git grep, past the options of git itself; undefined for any other command of git. */
function gitSearch({ args }: Program): Search | undefined {
  const command = args.findIndex(
    (word, index) => !word.startsWith('-') && !/^-[Cc]$/u.test(args[index - 1] ?? ''),
  )
  if (args[command] !== 'grep') return undefined
  const read = parsed(args.slice(command + 1), grepValued)
  const paths = [...named(read), ...args.slice(0, command)]
  const reads =
    has(read, 'no-exclude-standard') || (has(read, 'no-index') && !has(read, 'exclude-standard'))
  const ignored = { starts: startsOf(pathsOf(read)), safe: () => gitGrep(read) }
  return reads ? { paths, ignored } : { paths }
}

function agSearch({ name, args }: Program): Search {
  const read = parsed(args, agValued)
  if (name === 'ag' && !has(read, 'u U unrestricted skip-vcs-ignores'))
    return { paths: named(read) }
  const ignored = { starts: startsOf(pathsOf(read)), safe: () => gitGrep(read) }
  return { paths: named(read), ignored }
}

/** Programs that read or change the files whose names they are given. */
const readers = set('xargs parallel while cpio tar rsync sh bash zsh')

/** What a command searches, or undefined when it is no search. `line` holds every command of the same line. */
export function searchOf(
  command: SimpleCommand,
  line: readonly SimpleCommand[],
): Search | undefined {
  const program = programOf(command.words)
  const { name } = program
  if (name === 'rg') return ripgrepSearch(program)
  if (name === 'git') return gitSearch(program)
  if (name === 'ag' || name === 'ack') return agSearch(program)
  if (['find', 'gfind', 'fd', 'fdfind'].includes(name)) {
    const fed = line.filter(({ pipeline }) => pipeline === command.pipeline)
    const read = fed.some(({ words }) => words.slice(0, 2).some((word) => readers.has(word)))
    return findSearch(program, command.substituted || read)
  }
  return /grep$|^ug$/u.test(name) ? grepSearch(program) : undefined
}
