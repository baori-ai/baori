/** The code of one source file with its comments, text and regular expressions blanked. */
export interface CodeText {
  readonly code: string
  readonly certain: boolean
}

interface Token {
  readonly end: number
  readonly text: string
}

const UNSURE = -1
const TOKEN_START = /[\s'"`/]/
const BEFORE_REGEX =
  /(?:^|[(,=:[!&|?{};+\-*%<>~^]|(?:^|[^\p{L}\p{N}_$.])(?:return|typeof|instanceof|in|of|void|delete|throw|case|do|else|yield|await|new))$/u
const KEPT_AFTER = /(?:\bfrom|\bthis\s*\.\s*connection\s*(?:<[^()]*>)?\s*\()\s*$/u
const KEPT_TEXT = /^(['"])[^'"\\{}]*\1$/u
const LOOK_BACK = 64

function opensRegex(source: string, at: number): boolean {
  let last = at - 1
  while (last >= 0 && /\s/.test(source[last] ?? '')) last -= 1
  return BEFORE_REGEX.test(source.slice(Math.max(0, last + 1 - LOOK_BACK), last + 1))
}

function endOfQuoted(source: string, start: number): number {
  const quote = source[start]
  for (let at = start + 1; at < source.length; at += 1) {
    const char = source[at]
    if (char === '\\') at += 1
    else if (char === quote) return at + 1
    else if (char === '\n') return UNSURE
  }
  return UNSURE
}

function endOfRegex(source: string, start: number): number {
  let inSet = false
  for (let at = start + 1; at < source.length; at += 1) {
    const char = source[at]
    if (char === '\n') return UNSURE
    if (char === '\\') at += 1
    else if (char === '[') inSet = true
    else if (char === ']') inSet = false
    else if (char === '/' && !inSet) return at + 1
  }
  return UNSURE
}

function endOfSubstitution(source: string, start: number): number {
  let depth = 1
  let at = start
  while (at < source.length && depth > 0) {
    const char = source[at] ?? ''
    if (TOKEN_START.test(char)) {
      const token = tokenAt(source, at)
      if (token === undefined) return UNSURE
      at = token.end
    } else {
      if (char === '{') depth += 1
      if (char === '}') depth -= 1
      at += 1
    }
  }
  return at
}

function endOfTemplate(source: string, start: number): number {
  let at = start + 1
  while (at < source.length) {
    const char = source[at]
    if (char === '`') return at + 1
    if (char === '$' && source[at + 1] === '{') {
      at = endOfSubstitution(source, at + 2)
      if (at === UNSURE) return UNSURE
    } else {
      at += char === '\\' ? 2 : 1
    }
  }
  return UNSURE
}

function spaceAt(source: string, at: number): Token {
  let end = at
  while (end < source.length && /\s/.test(source[end] ?? '')) end += 1
  return { end, text: ' ' }
}

function commentAt(source: string, at: number): Token | undefined {
  if (source[at + 1] === '/') {
    const line = source.indexOf('\n', at)
    return { end: line === UNSURE ? source.length : line, text: ' ' }
  }
  const close = source.indexOf('*/', at + 2)
  return close === UNSURE ? undefined : { end: close + 2, text: ' ' }
}

function literalAt(source: string, at: number, char: string): Token | undefined {
  const reader = char === '/' ? endOfRegex : char === '`' ? endOfTemplate : endOfQuoted
  const end = reader(source, at)
  if (end === UNSURE) return undefined
  const text = source.slice(at, end)
  const kept =
    reader === endOfQuoted &&
    KEPT_TEXT.test(text) &&
    KEPT_AFTER.test(source.slice(Math.max(0, at - LOOK_BACK), at))
  return { end, text: kept ? text : '0' }
}

function tokenAt(source: string, at: number): Token | undefined {
  const char = source[at] ?? ''
  if (/\s/.test(char)) return spaceAt(source, at)
  if (char !== '/') return literalAt(source, at, char)
  if (source[at + 1] === '/' || source[at + 1] === '*') return commentAt(source, at)
  return opensRegex(source, at) ? literalAt(source, at, char) : { end: at + 1, text: '/' }
}

/**
 * Walks the text once and runs nothing. A run of space and a comment become one space, a string
 * becomes 0 unless it follows `from` or opens a this.connection() call, and a template or a
 * regular expression becomes 0. An unclosed token means the walk misread the text, so the
 * result is marked not certain.
 */
export function readCode(source: string): CodeText {
  const parts: string[] = []
  const next = new RegExp(TOKEN_START.source, 'g')
  let at = 0
  while (at < source.length) {
    next.lastIndex = at
    const stop = next.exec(source)?.index ?? source.length
    if (stop > at) parts.push(source.slice(at, stop))
    if (stop === source.length) break
    const token = tokenAt(source, stop)
    if (token === undefined) return { code: '', certain: false }
    if (token.text !== ' ' || parts.at(-1) !== ' ') parts.push(token.text)
    at = token.end
  }
  return { code: parts.join(''), certain: true }
}
