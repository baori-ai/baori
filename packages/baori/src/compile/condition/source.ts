const name = '[A-Za-z_$][\\w$]*'
const path = `${name}(?:\\??\\.${name})+`
const arrow = new RegExp(`^\\s*\\(?\\s*(${name})\\s*\\)?\\s*=>\\s*([^]*?)\\s*$`)
const comparison = new RegExp(`^(${path})\\s*(===|!==|==|!=|>=|<=|>|<)\\s*([^]+)$`)
const bare = new RegExp(`^(!?)\\s*(${path})$`)
const onlyPath = new RegExp(`^${path}$`)
const number = /^-?\d+(?:\.\d+)?$/
const quoted = /^(['"`])((?:\\.|(?!\1)[^\\])*)\1$/
const tokens = /'(?:\\.|[^'\\])*'|"(?:\\.|[^"\\])*"|`(?:\\.|[^`\\])*`|&&|\|\||[^]/g

/** The source of a condition, cut into its parameter and its body. */
export interface ArrowParts {
  readonly param: string
  readonly body: string
}

/** A part of a body reading a path, one comparison and what is on its right. */
export interface Compared {
  readonly left: string
  readonly operator: string
  readonly right: string
}

/** A part of a body reading a path alone, under ! or not. */
export interface BareRead {
  readonly negated: boolean
  readonly source: string
}

/** The parameter and the expression of an arrow function, or nothing for anything else. */
export function arrowOf(source: string): ArrowParts | undefined {
  const matched = arrow.exec(source)
  if (matched === null) return undefined
  const [, param = '', body = ''] = matched
  return { param, body }
}

export function comparedOf(part: string): Compared | undefined {
  const matched = comparison.exec(part)
  if (matched === null) return undefined
  const [, left = '', operator = '', right = ''] = matched
  return { left, operator, right }
}

export function bareOf(part: string): BareRead | undefined {
  const matched = bare.exec(part)
  if (matched === null) return undefined
  const [, negation, source = ''] = matched
  return { negated: negation === '!', source }
}

export const isPath = (text: string): boolean => onlyPath.test(text)

export const isNumber = (text: string): boolean => number.test(text)

/** The words inside a quoted string, escapes and all, or nothing if it is no quoted string. */
export const quotedWords = (text: string): string | undefined => quoted.exec(text)?.[2]

/** The context path of a source path with its parameter off, or nothing if it reads elsewhere. */
export function contextPath(param: string, source: string): string | undefined {
  const [root, ...rest] = source.replace(/\?/g, '').split('.')
  return root === param ? rest.join('.') : undefined
}

/** Splits at top-level && and ||, keeping a quoted string whole: the parts and what joins them. */
export function split(body: string): { parts: string[]; joins: string[] } {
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
