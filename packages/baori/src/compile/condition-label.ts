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

const arrow = /^\s*(?:async\s*)?\(?\s*([A-Za-z_$][\w$]*)\s*\)?\s*=>\s*([^]*?)\s*$/
const comparison = /^([\w$]+)\??\.([\w$.?]+)\s*(===|!==|==|!=|>=|<=|>|<)\s*(.+)$/
const bare = /^([\w$]+)\??\.([\w$.?]+)$/

function literal(text: string): string {
  return text.trim().replace(/^(['"`])(.*)\1$/, '$2')
}

function fromSource(param: string, body: string): string | undefined {
  const compared = comparison.exec(body)
  if (compared?.[1] === param) {
    const part = (index: number): string => String(compared[index])
    return `${spoken(part(2).replace(/\?/g, ''))} ${String(operators[part(3)])} ${literal(part(4))}`
  }
  const read = bare.exec(body)
  return read?.[1] === param ? spoken(String(read[2]).replace(/\?/g, '')) : undefined
}

/** The words of a condition: c.order.total > 100 is order total is over 100. */
export function conditionWords(source: string, reads: readonly string[]): string {
  const parts = arrow.exec(source)
  const derived = parts === null ? undefined : fromSource(String(parts[1]), String(parts[2]))
  return derived ?? reads.map(spoken).join(' and ')
}
