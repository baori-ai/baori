import { spawnSync } from 'node:child_process'
import { existsSync, readFileSync, writeFileSync } from 'node:fs'
import { join } from 'node:path'

import { envNotIgnored } from '../../errors/config/connections.js'
import { envListedIn } from './env-pattern.js'

const whole = new Set(['.baori', '.baori/', '/.baori', '/.baori/'])
const inside = new Set(['.baori/*', '/.baori/*'])

/** The line that keeps the embedded store file, storage/baori.db, and its side files out of git. */
const storageLine = 'storage/'

const storage = new Set(['storage', 'storage/', '/storage', '/storage/', 'storage/*', '/storage/*'])

/**
 * The lines that keep the committed records of .baori/ in git: the pinned folder, the freeze record of the case
 * tests, the highest attack library serial run, the record of the last release (the release chain's head), the
 * set-aside marker of baori leave, the config folder (the environments file) and the record of erased case
 * fingerprints, so a fresh clone checks the frozen tests, refuses an older library, continues the release numbers,
 * sees a project set aside, reads its environments and sweeps erased cases. Only the folder config/ is kept: the
 * generated .baori/config.d.ts stays ignored.
 */
export const keepLines: readonly string[] = [
  '!.baori/pinned/',
  '!.baori/frozen.json',
  '!.baori/attacks-seen.json',
  '!.baori/last-release.json',
  '!.baori/set-aside',
  '!.baori/config/',
  '!.baori/erased.json',
]

/** The lines that ignore the build output and keep the committed records in git. */
export const ignoreLines: readonly string[] = ['.baori/*', ...keepLines]

const IGNORED = 0
const NOT_IGNORED = 1

function textOf(file: string): string {
  try {
    return readFileSync(file, 'utf8')
  } catch (error) {
    if ((error as NodeJS.ErrnoException).code === 'ENOENT') return ''
    throw error
  }
}

/** The trimmed lines of a root .gitignore; a leading star-star slash is dropped, so a line in that form counts as the plain line. */
const linesOf = (root: string): string[] =>
  textOf(join(root, '.gitignore'))
    .split('\n')
    .map((line) => line.trim().replace(/^(!?)\*\*\//, '$1'))

/** The .baori lines to add: all of them when no line lists .baori, the missing keep lines after a .baori/* line. */
function baoriLinesToAdd(lines: readonly string[]): readonly string[] {
  if (lines.some((line) => inside.has(line)))
    return keepLines.filter((keep) => !lines.includes(keep))
  return lines.some((line) => whole.has(line)) ? [] : ignoreLines
}

/**
 * Ensures the build output under .baori/ and the store folder storage/ are ignored and the committed
 * records are not: it adds the .baori lines when no line lists .baori, the missing keep lines after a
 * .baori/* line, and the storage/ line when no line lists storage, and nothing twice. A project's own
 * lines are left as they are. Nothing is added when git already ignores and keeps each of them, as a
 * .gitignore above an app under agents/ does.
 */
export function ensureIgnored(root: string): void {
  const lines = linesOf(root)
  const added = [
    ...baoriLinesToAdd(lines),
    ...(lines.some((line) => storage.has(line)) ? [] : [storageLine]),
  ]
  if (added.length === 0 || gitHasEveryLine(root)) return
  const file = join(root, '.gitignore')
  const text = textOf(file)
  const joint = text === '' || text.endsWith('\n') ? '' : '\n'
  writeFileSync(file, `${text}${joint}${added.join('\n')}\n`)
}

function gitIgnores(root: string, path: string): boolean | undefined {
  const run = spawnSync('git', ['-c', 'core.excludesFile=', 'check-ignore', '-q', path], {
    cwd: root,
    stdio: 'ignore',
  })
  if (run.status === IGNORED) return true
  if (run.status === NOT_IGNORED) return false
  return undefined
}

/** A path under the build output, the store and each committed record, and whether git should ignore it. */
const expected: readonly (readonly [string, boolean])[] = [
  ['.baori/plans/plan.json', true],
  ['storage/baori.db', true],
  ...keepLines.map(
    (line) => [`${line.slice(1)}${line.endsWith('/') ? 'kept.json' : ''}`, false] as const,
  ),
]

/** Whether git, in a work tree, already ignores the build output and the store and keeps every committed record. */
function gitHasEveryLine(root: string): boolean {
  return expected.every(([path, ignored]) => gitIgnores(root, path) === ignored)
}

/**
 * What to tell a project whose .gitignore still ignores the pinned folder, so its pinned tool
 * lists and recorded answers would never be committed: the lines to use, counted from the list.
 * Nothing when the folder is kept.
 */
export function pinnedIgnoredNotice(root: string): readonly string[] {
  const ignored =
    gitIgnores(root, '.baori/pinned/pin.json') ?? linesOf(root).some((line) => whole.has(line))
  if (!ignored) return []
  return [
    '.gitignore ignores .baori/pinned/, so the pinned tool lists and recorded answers would ' +
      'not be committed. Replace its .baori line with these ' +
      `${String(ignoreLines.length)} lines:`,
    ...ignoreLines.map((line) => `  ${line}`),
  ]
}

/**
 * What git says of the project .env, with no machine-wide excludes file, since a teammate may not
 * have it. Undefined when the project is not in a git work tree or git is not installed.
 */
const gitIgnoresEnv = (root: string): boolean | undefined => gitIgnores(root, '.env')

/**
 * Stops the build when the project holds a .env git would not ignore, so no secret is committed.
 * Git answers inside a work tree; elsewhere the project .gitignore is read for its patterns.
 */
export function checkEnvIgnored(root: string): void {
  if (!existsSync(join(root, '.env'))) return
  const ignored = gitIgnoresEnv(root) ?? envListedIn(textOf(join(root, '.gitignore')))
  if (!ignored) throw envNotIgnored()
}
