/** Searches of a session outside the app: which are refused, and in what form they may run. */
import { isAbsolute, relative } from 'node:path'

import { takesIn } from './ignore-glob.js'
import { foldersAt, namedIn } from './named.js'
import type { Reach } from './reach.js'
import { closed, readsCases, typed } from './refusals.js'
import { searchOf } from './search/searches.js'
import type { SimpleCommand } from './simple-command.js'
import type { Asked } from './tool-call.js'

/** The folder a start stands for; one with a wildcard or an unknown part starts in the folder before it. */
function wholeOf(start: string, folder: string): string {
  const plain = start.replace(/(?:^|(?<=\/))[^/]*[*?[{\0].*$/u, '.')
  return isAbsolute(plain) ? plain : `${folder}/${plain}`
}

/** What is said of a shell command that searches ignored files at or above a saved case, or nothing. */
export function throughIgnored(
  line: readonly SimpleCommand[],
  reach: Reach,
  where: { readonly text: string; readonly all: readonly string[] },
): string | undefined {
  for (const command of line) {
    const ignored = searchOf(command, line)?.ignored
    if (ignored === undefined) continue
    const folders = foldersAt(line, command, where)
    const starts = ignored.starts.flatMap((start) =>
      folders.map((folder) => wholeOf(start, folder)),
    )
    const found = reach.casesBelow(starts)
    if (found === undefined) continue
    const files = folders.map((folder) => relative(folder, found.file))
    const comesIn = ignored.globs?.some((glob) => files.some((file) => takesIn(glob, file)))
    if (comesIn !== false) return readsCases(found.app, typed(ignored.safe(files)))
  }
  return undefined
}

type SearchCall = Extract<Asked, { kind: 'search' }>

/** The search to run in place of one of a tool that reads ignored files. */
const inGit = ({ words, start }: SearchCall): string => {
  const first =
    words === undefined
      ? ['ls-files', '-co', '--exclude-standard']
      : ['grep', '--untracked', '-e', words]
  return typed(['git', ...first, ...(start === '.' ? [] : ['--', start])])
}

/**
 * What is said of a call of a search tool: it starts in the app, its globs name the app, or it brings a saved case in.
 * `reads` says that the tool itself reads ignored files.
 */
export function searchTool(
  call: SearchCall,
  cwd: string,
  { reach, reads }: { readonly reach: Reach; readonly reads: boolean },
): string | undefined {
  const start = wholeOf(call.start, cwd)
  const globs = call.globs.filter((glob) => !glob.startsWith('!'))
  const words = {
    words: ['ls', ...globs],
    targets: [],
    documents: [],
    pipeline: 1,
    substituted: false,
  }
  const named = reach.at(call.start, cwd) ?? namedIn([words], [start], reach)
  if (named !== undefined) return closed(named)
  const taking = call.words === undefined ? [] : globs
  const found = reads || taking.length > 0 ? reach.casesBelow([start]) : undefined
  if (found === undefined) return undefined
  if (reads) return readsCases(found.app, inGit(call))
  const files = [start, cwd].map((folder) => relative(folder, found.file))
  const taken = taking.filter((glob) => files.some((file) => takesIn(glob, file)))
  if (taken.length === 0) return undefined
  return readsCases(found.app, `the same search without the glob ${taken.join(' ')}`)
}
