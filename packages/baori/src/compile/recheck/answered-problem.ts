import { BuildError } from '../../errors/BuildError.js'
import type { CatalogCode } from '../../errors/codes.js'
import { evaluatorStopped } from '../../errors/flow.js'
import { honestChildCodes } from './honest-codes.js'

const longestMessage = 2_000

const isHonest = (code: unknown): code is CatalogCode => honestChildCodes.has(code as CatalogCode)

const printable = (char: string): boolean => {
  const point = char.codePointAt(0) ?? 0
  return char === '\n' || (point >= 32 && (point < 127 || point > 159))
}

/** A message from the child as the build may print it: no control characters, and capped. */
export function cleaned(message: string, longest: number = longestMessage): string {
  const plain = Array.from(message).filter(printable).join('')
  return plain.length > longest ? `${plain.slice(0, longest)}...` : plain
}

/**
 * The error a problem the compile child answered becomes. It keeps its catalog code only when the
 * child could honestly give it; any other code is forged, and stops the build as evaluator-stopped.
 */
export function problemError(
  problem: { readonly code?: unknown; readonly message: string },
  subject: string,
): Error {
  const message = cleaned(problem.message)
  if (problem.code === undefined) return new Error(message)
  if (isHonest(problem.code)) return new BuildError(problem.code, message)
  const code = typeof problem.code === 'string' ? problem.code : JSON.stringify(problem.code)
  return evaluatorStopped(
    subject,
    `it answered the problem code ${cleaned(code, 60)}, which it cannot honestly give`,
  )
}
