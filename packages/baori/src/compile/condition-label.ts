import type { FlowNode } from '../flow/nodes.js'
import { spoken } from '../names.js'
import { schemaAt, type Scope } from './scope.js'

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

const name = '[A-Za-z_$][\\w$]*'
const path = `${name}(?:\\??\\.${name})+`
const arrow = new RegExp(`^\\s*\\(?\\s*(${name})\\s*\\)?\\s*=>\\s*([^]*?)\\s*$`)
const comparison = new RegExp(`^(${path})\\s*(===|!==|==|!=|>=|<=|>|<)\\s*([^]+)$`)
const bare = new RegExp(`^(!?)\\s*(${path})$`)
const onlyPath = new RegExp(`^${path}$`)
const number = /^-?\d+(?:\.\d+)?$/
const quoted = /^(['"`])((?:\\.|(?!\1)[^\\])*)\1$/
const tokens = /'(?:\\.|[^'\\])*'|"(?:\\.|[^"\\])*"|`(?:\\.|[^`\\])*`|&&|\|\||[^]/g

/** The context path of a source path with its parameter off, or nothing if it reads elsewhere. */
function contextPath(param: string, source: string): string | undefined {
  const [root, ...rest] = source.replace(/\?/g, '').split('.')
  return root === param ? rest.join('.') : undefined
}

/** The words of a quoted string. An escape would read altered, so a string with one has none. */
function stringWords(text: string): string | undefined {
  const words = quoted.exec(text)?.[2]
  if (words === undefined || /\\|\${/.test(words)) return undefined
  return words.trim() === '' ? undefined : words
}

function rightWords(param: string, right: string): string | undefined {
  if (number.test(right) || right === 'true' || right === 'false') return right
  if (!onlyPath.test(right)) return stringWords(right)
  const read = contextPath(param, right)
  return read === undefined ? undefined : spoken(read)
}

function comparedWords(param: string, part: string): string | undefined {
  const compared = comparison.exec(part)
  if (compared === null) return undefined
  const [, left = '', operator = '', right = ''] = compared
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
  const read = bare.exec(part)
  if (read === null) return undefined
  const [, negation, source = ''] = read
  const context = contextPath(param, source)
  if (context === undefined) return undefined
  return negation === '!' ? negativeWords(context, scope) : positiveWords(context, scope)
}

function partWords(param: string, part: string, scope: Scope | undefined): string | undefined {
  const trimmed = part.trim()
  return comparedWords(param, trimmed) ?? bareWords(param, trimmed, scope)
}

/** Splits at top-level && and ||, keeping a quoted string whole: the parts and what joins them. */
function split(body: string): { parts: string[]; joins: string[] } {
  const parts: string[] = []
  const joins: string[] = []
  let part = ''
  for (const [token] of body.matchAll(tokens)) {
    if (token === '&&' || token === '||') {
      joins.push(token)
      parts.push(part)
      part = ''
    } else {
      part += token
    }
  }
  return { parts: [...parts, part], joins }
}

/**
 * The words of a condition, from its source alone: c.order.total > 100 is order total is over 100.
 * Nothing when it is too complicated to say, so no code text can reach a title or a label.
 * With a scope, a bare read says what its schema allows; without one it stays its spoken path.
 */
export function conditionWords(source: string, scope?: Scope): string | undefined {
  const matched = arrow.exec(source)
  if (matched === null) return undefined
  const [, param = '', body = ''] = matched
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
