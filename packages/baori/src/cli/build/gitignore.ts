import { readFileSync, writeFileSync } from 'node:fs'
import { join } from 'node:path'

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
