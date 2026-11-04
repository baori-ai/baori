import type { FlowNode } from '../flow/nodes.js'
import { spoken } from '../names.js'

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

function stringWords(text: string): string | undefined {
  const words = quoted.exec(text)?.[2]?.replace(/\\(.)/g, '$1')
  return words === undefined || words.includes('${') || words.trim() === '' ? undefined : words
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

function bareWords(param: string, part: string): string | undefined {
  const read = bare.exec(part)
  if (read === null) return undefined
  const [, negation, source = ''] = read
  const context = contextPath(param, source)
  if (context === undefined) return undefined
  return negation === '!' ? `not ${spoken(context)}` : spoken(context)
}

function partWords(param: string, part: string): string | undefined {
  const trimmed = part.trim()
  return comparedWords(param, trimmed) ?? bareWords(param, trimmed)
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
 */
export function conditionWords(source: string): string | undefined {
  const matched = arrow.exec(source)
  if (matched === null) return undefined
  const [, param = '', body = ''] = matched
  const { parts, joins } = split(body)
  const words = parts.map((part) => partWords(param, part))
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
