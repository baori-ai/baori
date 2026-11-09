const SPECIAL = /[.+^${}()|\\]/gu

function globToRegex(glob: string): RegExp {
  const body = glob
    .replace(SPECIAL, (char) => `\\${char}`)
    .replaceAll('*', '[^/]*')
    .replaceAll('?', '[^/]')
  return new RegExp(`^${body}$`, 'u')
}

function matchesEnv(pattern: string): boolean {
  if (pattern.endsWith('/')) return false
  const unanchored = pattern.replace(/^\//u, '').replace(/^\*\*\//u, '')
  if (unanchored.includes('/')) return false
  return globToRegex(unanchored).test('.env')
}

/**
 * Whether a .gitignore text ignores the .env beside it, read the way git reads it: blank lines and
 * comments are skipped, and the last matching line wins, so a later !.env takes the file back.
 */
export function envListedIn(text: string): boolean {
  let ignored = false
  for (const raw of text.split('\n')) {
    const line = raw.trim()
    if (line === '' || line.startsWith('#')) continue
    const negated = line.startsWith('!')
    if (matchesEnv(negated ? line.slice(1) : line)) ignored = !negated
  }
  return ignored
}
