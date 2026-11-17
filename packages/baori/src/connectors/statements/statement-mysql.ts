/** A form a MySQL statement may not hold, and the words of its refusal. */
interface Refused {
  readonly form: RegExp
  readonly words: string
}

const EVERY: readonly Refused[] = [
  {
    form: /\b(?:CREATE|ALTER|DROP|RENAME)\b|^\s*TRUNCATE\b|\bTRUNCATE\s+TABLE\b/iu,
    words: 'holds DDL, which MySQL commits at once and no rollback undoes',
  },
  { form: /\b(?:UN)?LOCK\s+(?:TABLES?|INSTANCE)\b/iu, words: 'holds LOCK TABLES or UNLOCK TABLES' },
  {
    form: /\bINTO\s+(?:OUTFILE|DUMPFILE)\b|\bLOAD\s+(?:DATA|XML)\b/iu,
    words: 'holds INTO OUTFILE, INTO DUMPFILE or LOAD DATA, which reach files on the server',
  },
  {
    form: /\b(?:GET_LOCK|RELEASE_LOCK|RELEASE_ALL_LOCKS)\s*\(/iu,
    words: 'holds GET_LOCK or RELEASE_LOCK',
  },
  { form: /\b(?:SLEEP|BENCHMARK)\s*\(/iu, words: 'holds SLEEP or BENCHMARK' },
  {
    form: /^\s*SET\b|@@[\w.]+\s*:=/iu,
    words: 'sets a global or session variable',
  },
  { form: /^\s*HANDLER\b/iu, words: 'holds HANDLER' },
]

const READ: readonly Refused[] = [
  {
    form: /\bDELETE\b|(?:^|\))\s*(?:INSERT|REPLACE|UPDATE)\b(?!\s*\()/iu,
    words: 'is marked read but writes. Mark it write',
  },
  { form: /^\s*CALL\b/iu, words: 'is marked read but calls a procedure' },
]

/**
 * The refusal of a MySQL statement's code, the SQL the server runs with its comments and quoted
 * text left out and its executable comments kept, or undefined when it holds no refused form.
 */
export function mysqlRefusal(code: string, access: 'read' | 'write'): string | undefined {
  const forms = access === 'read' ? [...EVERY, ...READ] : EVERY
  return forms.find(({ form }) => form.test(code))?.words
}
