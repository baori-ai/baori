import { spawnSync } from 'node:child_process'
import { existsSync, readFileSync, writeFileSync } from 'node:fs'
import { join } from 'node:path'

import { envNotIgnored } from '../../errors/config/connections.js'
import { envListedIn } from './env-pattern.js'

const whole = new Set(['.baori', '.baori/', '/.baori', '/.baori/'])
const inside = new Set(['.baori/*', '/.baori/*'])

/** The line that keeps the embedded store file, storage/baori.db, and its side files out of git. */
export const storageLine = 'storage/'

const storage = new Set(['storage', 'storage/', '/storage', '/storage/', 'storage/*', '/storage/*'])

/** The two lines that ignore the build output and keep the pinned folder in git. */
export const ignoreLines = ['.baori/*', '!.baori/pinned/'] as const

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

const linesOf = (root: string): string[] =>
  textOf(join(root, '.gitignore'))
    .split('\n')
    .map((line) => line.trim())

/**
 * Ensures the build output under .baori/ and the store folder storage/ are ignored and the pinned
 * folder is not: it adds the two .baori lines when no line lists .baori and the storage/ line when
 * no line lists storage, and nothing twice. A project's own lines are left as they are.
 */
export function ensureIgnored(root: string): void {
  const lines = linesOf(root)
  const added = [
    ...(lines.some((line) => whole.has(line) || inside.has(line)) ? [] : ignoreLines),
    ...(lines.some((line) => storage.has(line)) ? [] : [storageLine]),
  ]
  if (added.length === 0) return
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

/**
 * What to tell a project whose .gitignore still ignores the pinned folder, so its pinned tool
 * lists and recorded answers would never be committed: the two lines to use. Nothing when the
 * folder is kept.
 */
export function pinnedIgnoredNotice(root: string): readonly string[] {
  const ignored =
    gitIgnores(root, '.baori/pinned/pin.json') ?? linesOf(root).some((line) => whole.has(line))
  if (!ignored) return []
  return [
    '.gitignore ignores .baori/pinned/, so the pinned tool lists and recorded answers would ' +
      'not be committed. Replace its .baori line with these two lines:',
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
