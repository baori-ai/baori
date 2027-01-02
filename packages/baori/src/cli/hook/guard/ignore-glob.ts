/**
 * A glob as git and ripgrep read it, as one regular expression: a glob with no slash holds at every depth, and a star
 * stops at a slash and takes a leading dot. Letter case is left out, and a glob that cannot be read matches everything,
 * so a doubt ends in a refusal.
 */
const pieces = /\*\*\/|\*\*|\*|\?|\[[!^]?[^\]]*\]|[^*?[]/gu

const stars: ReadonlyMap<string, string> = new Map([
  ['**/', '(?:.*/)?'],
  ['**', '.*'],
  ['*', '[^/]*'],
  ['?', '[^/]'],
])
/** What a brace and a comma mean when they stand in a group such as {a,b}. */
const group: ReadonlyMap<string, string> = new Map([
  ['{', '(?:'],
  [',', '|'],
  ['}', ')'],
])

const sourceOf = (piece: string, grouped: boolean): string => {
  if (piece.length > 1 && piece.startsWith('[')) return piece.replace(/^\[!/u, '[^')
  const plain = piece.replace(/[\\^$.*+?()[\]{}|/-]/gu, '\\$&')
  return stars.get(piece) ?? (grouped ? group.get(piece) : undefined) ?? plain
}

export function ignoreGlob(glob: string): RegExp {
  const atAnyDepth = !glob.replace(/\/$/u, '').includes('/')
  const grouped = /\{[^{}]*\}/u.test(glob)
  const found = glob.replace(/^\//u, '').match(pieces) ?? []
  const body = found.map((piece) => sourceOf(piece, grouped)).join('')
  try {
    return new RegExp(`^${atAnyDepth ? '(?:.*/)?' : ''}(?:${body})$`, 'iu')
  } catch {
    return /^/u
  }
}

/**
 * Whether a glob given to ripgrep brings a git-ignored saved case back into the search: it wins over .gitignore when it
 * holds for the cases folder and for the file in it.
 */
export function takesIn(glob: string, file: string): boolean {
  if (glob === '' || glob.startsWith('!')) return false
  const pattern = ignoreGlob(glob)
  return pattern.test(file) && pattern.test(file.slice(0, file.lastIndexOf('/')))
}
