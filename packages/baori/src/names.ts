/** refund becomes Refund, with no other change of case. */
export const capital = (text: string): string => text.charAt(0).toUpperCase() + text.slice(1)

/** Refund becomes refund; a word starting with two capitals, such as VIP, stays. */
export function lowerFirst(text: string): string {
  return /^[A-Z]{2}/.test(text) ? text : text.charAt(0).toLowerCase() + text.slice(1)
}

function words(name: string): string[] {
  return name
    .replace(/([a-z0-9])([A-Z])/g, '$1 $2')
    .replace(/[-_.\s]+/g, ' ')
    .trim()
    .split(' ')
    .filter((word) => word !== '')
}

/** LookupOrder becomes lookupOrder: the default key of a step. */
export function camelCase(name: string): string {
  const [first = '', ...rest] = words(name)
  return first.toLowerCase() + rest.map((word) => capital(word.toLowerCase())).join('')
}

/** fraud.ok becomes FraudOk: the tail of a gate id. */
export function pascalCase(name: string): string {
  return words(name)
    .map((word) => capital(word.toLowerCase()))
    .join('')
}

/** LookupOrder becomes lookup-order: the name in agent.yaml. */
export function kebabCase(name: string): string {
  return words(name)
    .map((word) => word.toLowerCase())
    .join('-')
}

/** FraudCheck becomes Fraud check: the default title. */
export function sentenceCase(name: string): string {
  return capital(spoken(name))
}

/** order.total becomes order total: a path read aloud. */
export function spoken(name: string): string {
  return words(name)
    .map((word) => word.toLowerCase())
    .join(' ')
}
