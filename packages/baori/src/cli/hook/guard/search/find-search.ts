/** find and fd: they only list names, unless something then reads or changes the files they found. */
import { ignoreGlob } from '../ignore-glob.js'
import { parsed, type Program } from '../programs.js'
import { gitFiles, has, type Search, set, startsOf } from './search-parts.js'

const fdValued = set('e E d t c j S extension exclude max-depth min-depth type color threads size')
const acting = /^-(?:exec|execdir|ok|okdir|delete|x|X)$|^--exec/u

/** The name of a saved case, to see whether a name test of find lets one through. */
const caseName = 'C-01M89HTRXP29V1Q0SWGP814FR5.yaml'

/** Whether the name tests of find leave every saved case out. With an "or" or a "not" in the command this is not read. */
const leavesCasesOut = (args: readonly string[], names: readonly string[]): boolean =>
  !args.some((word) => /^(?:!|-not|-o|-or|,)$/u.test(word)) &&
  names.some((name) => !ignoreGlob(name).test(caseName))

/** One find or fd; `read` says that another command reads or changes what it lists. */
export function findSearch({ name, args }: Program, read: boolean): Search {
  const act = args.findIndex((word) => acting.test(word))
  if (act === -1 && !read) return { paths: args }
  if (name.startsWith('fd')) {
    const given = parsed(act === -1 ? args : args.slice(0, act), fdValued)
    const starts = startsOf(given.rest.slice(1))
    if (!has(given, 'I u no-ignore no-ignore-vcs unrestricted')) return { paths: args }
    return { paths: args, ignored: { starts, safe: () => gitFiles(starts, []) } }
  }
  const names = args.filter((_word, index) => /^-i?name$/u.test(args[index - 1] ?? ''))
  if (leavesCasesOut(args, names)) return { paths: args }
  const first = args.findIndex((word) => /^[-(!]/u.test(word))
  const starts = startsOf(args.slice(0, first === -1 ? args.length : first))
  return { paths: args, ignored: { starts, safe: () => gitFiles(starts, names) } }
}
