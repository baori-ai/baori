import { readCode } from './code-text.js'

const CALL = /\bthis\s*\.\s*connection\s*(?:<[^()]*>)?\s*\(([^)]*)\)/gu
const LITERAL = /\bthis\s*\.\s*connection\s*(?:<[^()]*>)?\s*\(\s*(['"])([^'"\\]*)\1\s*\)/gu

/** The this.connection() calls of a tool file: the names given as literals, and whether any was not one. */
export interface ConnectionCalls {
  readonly names: readonly string[]
  readonly unread: boolean
}

/**
 * Reads the this.connection() calls of a source text. A call counts only in code, never in a
 * comment or a string, and its argument must be one string literal.
 */
export function connectionCalls(source: string): ConnectionCalls {
  const { code, certain } = readCode(source)
  const inCode = [...code.matchAll(CALL)].map((match) => match[1]?.trim())
  const names = [...source.matchAll(LITERAL)].map((match) => match[2] ?? '')
  const literal = inCode.every((argument) => argument === '0')
  return {
    names: [...new Set(names)].sort(),
    unread: !certain || !literal || names.length !== inCode.length,
  }
}
