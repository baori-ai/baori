import { spawnSync } from 'node:child_process'
import { existsSync, readFileSync, writeFileSync } from 'node:fs'
import { join } from 'node:path'

import { envNotIgnored } from '../../errors/config/connections.js'
import { envListedIn } from './env-pattern.js'

const listed = new Set(['.baori', '.baori/', '/.baori', '/.baori/'])

function textOf(file: string): string {
  try {
    return readFileSync(file, 'utf8')
  } catch (error) {
    if ((error as NodeJS.ErrnoException).code === 'ENOENT') return ''
    throw error
  }
}

/** Ensures .baori/ is ignored by the project: it adds one line when none lists it, and nothing twice. */
export function ensureIgnored(root: string): void {
  const file = join(root, '.gitignore')
  const text = textOf(file)
  if (text.split('\n').some((line) => listed.has(line.trim()))) return
  const joint = text === '' || text.endsWith('\n') ? '' : '\n'
  writeFileSync(file, `${text}${joint}.baori/\n`)
}

const IGNORED = 0
const NOT_IGNORED = 1

/**
 * What git says of the project .env, with no machine-wide excludes file, since a teammate may not
 * have it. Undefined when the project is not in a git work tree or git is not installed.
 */
function gitIgnoresEnv(root: string): boolean | undefined {
  const run = spawnSync('git', ['-c', 'core.excludesFile=', 'check-ignore', '-q', '.env'], {
    cwd: root,
    stdio: 'ignore',
  })
  if (run.status === IGNORED) return true
  if (run.status === NOT_IGNORED) return false
  return undefined
}

/**
 * Stops the build when the project holds a .env git would not ignore, so no secret is committed.
 * Git answers inside a work tree; elsewhere the project .gitignore is read for its patterns.
 */
export function checkEnvIgnored(root: string): void {
  if (!existsSync(join(root, '.env'))) return
  const ignored = gitIgnoresEnv(root) ?? envListedIn(textOf(join(root, '.gitignore')))
  if (!ignored) throw envNotIgnored()
}
