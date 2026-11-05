import type { FlowNode } from '../../flow/nodes.js'
import { spoken } from '../../names.js'
import { schemaAt, type Scope } from '../scope.js'
import {
  arrowOf,
  bareOf,
  comparedOf,
  contextPath,
  isNumber,
  isPath,
  quotedWords,
  split,
} from './source.js'

const operators: Readonly<Record<string, string>> = {
  '===': 'is',
  '==': 'is',
  '!==': 'is not',
  '!=': 'is not',
  '>=': 'is at least',
  '<=': 'is at most',
  '>': 'is over',
  '<': 'is under',
}

const nothing: Readonly<Record<string, string>> = {
  '===': 'is not set',
  '==': 'is not set',
  '!==': 'is set',
  '!=': 'is set',
}

/** The words of a quoted string. An escape would read altered, so a string with one has none. */
function stringWords(text: string): string | undefined {
  const words = quotedWords(text)
  if (words === undefined || /\\|\${/.test(words)) return undefined
  return words.trim() === '' ? undefined : words
}

function rightWords(param: string, right: string): string | undefined {
  if (isNumber(right) || right === 'true' || right === 'false') return right
  if (!isPath(right)) return stringWords(right)
  const read = contextPath(param, right)
  return read === undefined ? undefined : spoken(read)
}

function comparedWords(param: string, part: string): string | undefined {
  const compared = comparedOf(part)
  if (compared === undefined) return undefined
  const { left, operator, right } = compared
  const read = contextPath(param, left)
  if (read === undefined) return undefined
  const said = spoken(read)
  if (right === 'null' || right === 'undefined') {
    return operator in nothing ? `${said} ${String(nothing[operator])}` : undefined
  }
  const words = rightWords(param, right)
  return words === undefined ? undefined : `${said} ${String(operators[operator])} ${words}`
}

/** A boolean path said with its last segment as the predicate: payment.ok is payment is ok. */
function predicated(path: string, verb: 'is' | 'is not'): string {
  const dot = path.lastIndexOf('.')
  if (dot >= 0) return `${spoken(path.slice(0, dot))} ${verb} ${spoken(path.slice(dot + 1))}`
  return verb === 'is' ? spoken(path) : `not ${spoken(path)}`
}

function positiveWords(path: string, scope: Scope | undefined): string {
  if (scope === undefined) return spoken(path)
  const schema = schemaAt(scope, path)
  if (schema?.type !== 'boolean') return `${spoken(path)} is set`
  const described = schema.description
  return typeof described === 'string' && described.trim() !== ''
    ? described
    : predicated(path, 'is')
}

function negativeWords(path: string, scope: Scope | undefined): string {
  if (scope === undefined) return `not ${spoken(path)}`
  return schemaAt(scope, path)?.type === 'boolean'
    ? predicated(path, 'is not')
    : `${spoken(path)} is not set`
}

function bareWords(param: string, part: string, scope: Scope | undefined): string | undefined {
  const read = bareOf(part)
  if (read === undefined) return undefined
  const context = contextPath(param, read.source)
  if (context === undefined) return undefined
  return read.negated ? negativeWords(context, scope) : positiveWords(context, scope)
}

function partWords(param: string, part: string, scope: Scope | undefined): string | undefined {
  const trimmed = part.trim()
  return comparedWords(param, trimmed) ?? bareWords(param, trimmed, scope)
}

/**
 * The words of a condition, from its source alone: c.order.total > 100 is order total is over 100.
 * Nothing when it is too complicated to say, so no code text can reach a title or a label.
 * With a scope, a bare read says what its schema allows; without one it stays its spoken path.
 */
export function conditionWords(source: string, scope?: Scope): string | undefined {
  const arrow = arrowOf(source)
  if (arrow === undefined) return undefined
  const { param, body } = arrow
  const { parts, joins } = split(body)
  const words = parts.map((part) => partWords(param, part, scope))
  if (words.includes(undefined)) return undefined
  const either = joins.includes('&&') ? ', or ' : ' or '
  const joiners = joins.map((join) => (join === '&&' ? ' and ' : either))
  return words.map((word, index) => `${String(word)}${joiners[index] ?? ''}`).join('')
}

/** The label a line gave its condition; a blank one counts as none. */
export function givenWords(node: FlowNode): string | undefined {
  const label = node.condition?.label
  return label?.trim() === '' ? undefined : label
}
