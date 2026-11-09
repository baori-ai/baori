import { existsSync, readFileSync, writeFileSync } from 'node:fs'
import { join } from 'node:path'

import { envNotIgnored } from '../../errors/config/connections.js'

const listed = new Set(['.baori', '.baori/', '/.baori', '/.baori/'])
const envListed = new Set(['.env', '/.env', '.env*', '/.env*'])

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

/** Stops the build when the project holds a .env its .gitignore does not list, so no secret is committed. */
export function checkEnvIgnored(root: string): void {
  if (!existsSync(join(root, '.env'))) return
  const lines = textOf(join(root, '.gitignore')).split('\n')
  if (lines.some((line) => envListed.has(line.trim()))) return
  throw envNotIgnored()
}
