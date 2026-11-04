/** Where a sentence points: the class, its title and key, and the flow line. */
export interface Where {
  readonly cls: string
  readonly title: string
  readonly key: string
  readonly line: number
  readonly flow: string
}

/** The words that place a step: line 3 of the Refund flow ("Look up the order", key order). */
export function place(where: Where): string {
  const line = `on line ${String(where.line)} of the ${where.flow} flow`
  return `${line} ("${where.title}", key ${where.key})`
}

/** Joins names the way a sentence does: a, b and c, or a, b or c. */
export function listed(names: readonly string[], word = 'and'): string {
  if (names.length < 2) return names.join('')
  return `${names.slice(0, -1).join(', ')} ${word} ${names.slice(-1).join('')}`
}
