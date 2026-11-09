import { readCode } from './code-text.js'

const CALL = /\bthis\s*\.\s*connection\s*(?:<[^()]*>)?\s*\(([^)]*)\)/gu
const LITERAL = /^(['"])([^'"\\]*)\1$/u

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
  const inCode = [...code.matchAll(CALL)].map((match) => match[1]?.trim() ?? '')
  const names = inCode.flatMap((argument) => LITERAL.exec(argument)?.[2] ?? [])
  return {
    names: [...new Set(names)].sort(),
    unread: !certain || names.length !== inCode.length,
  }
}
