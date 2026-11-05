import type { ConditionCheck } from '@baori/contract'

import { schemaAt, type Scope } from '../scope.js'
import { arrowOf, bareOf, comparedOf, contextPath, isNumber, quotedWords, split } from './source.js'

type Op = ConditionCheck['op']
type Value = ConditionCheck['value']

const ordered: readonly string[] = ['>', '>=', '<', '<=']
const strict: readonly string[] = ['===', '!==']

function literalOf(right: string): { readonly value: Value } | undefined {
  if (isNumber(right)) return { value: Number(right) }
  if (right === 'true') return { value: true }
  if (right === 'false') return { value: false }
  if (right === 'null') return { value: null }
  const words = quotedWords(right)
  if (words === undefined || /\\|\${/.test(words)) return undefined
  return { value: words }
}

function comparedCheck(param: string, body: string): ConditionCheck | undefined {
  const compared = comparedOf(body)
  if (compared === undefined) return undefined
  const read = contextPath(param, compared.left)
  const literal = literalOf(compared.right)
  if (read === undefined || literal === undefined) return undefined
  if (strict.includes(compared.operator)) {
    return { read, op: compared.operator as Op, value: literal.value }
  }
  if (!ordered.includes(compared.operator) || typeof literal.value !== 'number') return undefined
  return { read, op: compared.operator as Op, value: literal.value }
}

function bareCheck(param: string, body: string, scope: Scope): ConditionCheck | undefined {
  const bare = bareOf(body)
  if (bare === undefined) return undefined
  const read = contextPath(param, bare.source)
  if (read === undefined || schemaAt(scope, read)?.type !== 'boolean') return undefined
  return { read, op: '===', value: !bare.negated }
}

/**
 * The condition as data the guard can check, from its source alone. There is one only when the whole body is one path on
 * the parameter, one comparison and one literal, or a bare boolean read: the guard never guesses at anything else.
 */
export function conditionCheck(source: string, scope: Scope): ConditionCheck | undefined {
  const arrow = arrowOf(source)
  if (arrow === undefined || split(arrow.body).joins.length > 0) return undefined
  return comparedCheck(arrow.param, arrow.body) ?? bareCheck(arrow.param, arrow.body, scope)
}
