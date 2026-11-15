/** What the build reads from a statement's SQL: whether it holds more than one command, and the $n it names. */
export interface SqlShape {
  readonly commands: number
  readonly placeholders: ReadonlySet<number>
}

const DOLLAR_TAG = /^\$(?:[A-Za-z_][A-Za-z0-9_]*)?\$/u

function skipQuoted(sql: string, at: number, quote: string): number {
  let index = at + 1
  while (index < sql.length) {
    if (sql[index] === quote && sql[index + 1] === quote) index += 2
    else if (sql[index] === quote) return index + 1
    else index += 1
  }
  return index
}

function skippedComment(sql: string, at: number): number | undefined {
  const two = sql.slice(at, at + 2)
  if (two === '--') {
    const end = sql.indexOf('\n', at)
    return end === -1 ? sql.length : end
  }
  if (two !== '/*') return undefined
  const end = sql.indexOf('*/', at + 2)
  return end === -1 ? sql.length : end + 2
}

function skipped(sql: string, at: number): number | undefined {
  const comment = skippedComment(sql, at)
  if (comment !== undefined) return comment
  const char = sql[at]
  if (char === "'" || char === '"') return skipQuoted(sql, at, char)
  const tag = char === '$' ? DOLLAR_TAG.exec(sql.slice(at))?.[0] : undefined
  if (tag === undefined) return undefined
  const end = sql.indexOf(tag, at + tag.length)
  return end === -1 ? sql.length : end + tag.length
}

/** The code of a statement with its comments, quoted text and dollar-quoted bodies left out. */
function codeOf(sql: string): string {
  let code = ''
  let at = 0
  while (at < sql.length) {
    const next = skipped(sql, at)
    if (next === undefined) {
      code += sql[at] ?? ''
      at += 1
    } else {
      code += ' '
      at = next
    }
  }
  return code
}

/**
 * The shape of a statement's SQL as the build checks it: the commands it holds, counted by the
 * semicolons outside quoted text and comments with one trailing semicolon allowed, and the
 * positional parameters it names.
 */
export function sqlShape(sql: string): SqlShape {
  const code = codeOf(sql).trim().replace(/;\s*$/u, '')
  const commands = code === '' ? 0 : code.split(';').length
  const placeholders = new Set([...code.matchAll(/\$(\d+)/gu)].map((match) => Number(match[1])))
  return { commands, placeholders }
}
