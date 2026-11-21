/** The step tables and orders one fold of many events made itself: no one else holds them yet, so it adds in place. */
let fold: WeakSet<object> | undefined

/** Runs one fold of many events, so a run built step by step does not copy every step at every event. */
export const folding = <T>(work: () => T): T => {
  fold = new WeakSet()
  try {
    return work()
  } finally {
    fold = undefined
  }
}

const made = <T extends object>(value: T): T => {
  fold?.add(value)
  return value
}

/** The table with one more or one changed entry: a copy, unless this fold made the table. */
export const withEntry = <T>(
  table: Readonly<Record<string, T>>,
  key: string,
  value: T,
): Readonly<Record<string, T>> =>
  fold?.has(table) === true
    ? Object.assign(table, { [key]: value })
    : made({ ...table, [key]: value })

/** The list with one more item at its end: a copy, unless this fold made the list. */
export const withItem = (list: readonly string[], item: string): readonly string[] => {
  if (fold?.has(list) !== true) return made([...list, item])
  ;(list as string[]).push(item)
  return list
}
