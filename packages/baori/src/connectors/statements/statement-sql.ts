/**
 * What the build reads from a statement's SQL: whether it holds more than one command, the $n it
 * names, how many ? it holds, which MySQL fills in order, and the code the server runs.
 */
export interface SqlShape {
  readonly code: string
  readonly commands: number
  readonly placeholders: ReadonlySet<number>
  readonly marks: number
}

/** The database a statement's SQL is read for: Postgres, or MySQL with its own quotes and comments. */
export type Dialect = 'postgres' | 'mysql'

const DOLLAR_TAG = /^\$(?:[A-Za-z_][A-Za-z0-9_]*)?\$/u
const EXECUTABLE = /^\/\*(?:![0-9]*|\+)/u

/** A statement's SQL and the database it is read for. */
interface Source {
  readonly sql: string
  readonly dialect: Dialect
}

function skipQuoted({ sql, dialect }: Source, at: number): number {
  const quote = sql[at]
  const escapes = dialect === 'mysql' && quote !== '`'
  let index = at + 1
  while (index < sql.length) {
    if (escapes && sql[index] === '\\') index += 2
    else if (sql[index] === quote && sql[index + 1] === quote) index += 2
    else if (sql[index] === quote) return index + 1
    else index += 1
  }
  return index
}

function lineComment({ sql, dialect }: Source, at: number): boolean {
  if (dialect === 'postgres') return sql.slice(at, at + 2) === '--'
  return sql[at] === '#' || /^--(?:\s|$)/u.test(sql.slice(at, at + 3))
}

function skippedComment(source: Source, at: number): number | undefined {
  const { sql } = source
  if (lineComment(source, at)) {
    const end = sql.indexOf('\n', at)
    return end === -1 ? sql.length : end
  }
  if (sql.slice(at, at + 2) !== '/*') return undefined
  const end = sql.indexOf('*/', at + 2)
  return end === -1 ? sql.length : end + 2
}

function skippedDollar({ sql, dialect }: Source, at: number): number | undefined {
  const tag =
    sql[at] === '$' && dialect === 'postgres' ? DOLLAR_TAG.exec(sql.slice(at))?.[0] : undefined
  if (tag === undefined) return undefined
  const end = sql.indexOf(tag, at + tag.length)
  return end === -1 ? sql.length : end + tag.length
}

function skipped(source: Source, at: number): number | undefined {
  const comment = skippedComment(source, at)
  if (comment !== undefined) return comment
  const char = source.sql[at]
  const quoted = char === "'" || char === '"' || (char === '`' && source.dialect === 'mysql')
  return quoted ? skipQuoted(source, at) : skippedDollar(source, at)
}

/** The length of the MySQL executable comment marker at a place, opening or closing, if one is there. */
function marker(source: Source, at: number, executable: boolean): number | undefined {
  if (executable) return source.sql.slice(at, at + 2) === '*/' ? 2 : undefined
  const opening = source.dialect === 'mysql' ? EXECUTABLE.exec(source.sql.slice(at)) : null
  return opening === null ? undefined : opening[0].length
}

/**
 * The code of a statement with its comments, quoted text and dollar-quoted bodies left out. For
 * MySQL a backslash escapes the next character in quoted text, a backtick quotes a name, and # or
 * -- with a space after it starts a comment. A MySQL executable comment, slash-star-bang with an
 * optional version or slash-star-plus for optimizer hints, is code the server runs, so its body is
 * kept as code and only its markers are left out.
 */
function codeOf(sql: string, dialect: Dialect): string {
  let code = ''
  let at = 0
  let executable = false
  while (at < sql.length) {
    const marks = marker({ sql, dialect }, at, executable)
    const next = marks === undefined ? skipped({ sql, dialect }, at) : at + marks
    if (marks !== undefined) executable = !executable
    code += next === undefined ? (sql[at] ?? '') : ' '
    at = next ?? at + 1
  }
  return code
}

/**
 * The shape of a statement's SQL as the build checks it: the commands it holds, counted by the
 * semicolons outside quoted text and comments with one trailing semicolon allowed, the positional
 * parameters it names and the ? marks it holds.
 */
export function sqlShape(sql: string, dialect: Dialect = 'postgres'): SqlShape {
  const code = codeOf(sql, dialect).trim().replace(/;\s*$/u, '')
  const commands = code === '' ? 0 : code.split(';').length
  const placeholders = new Set([...code.matchAll(/\$(\d+)/gu)].map((match) => Number(match[1])))
  const marks = [...code.matchAll(/\?/gu)].length
  return { code, commands, placeholders, marks }
}
