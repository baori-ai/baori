type Source = Readonly<Record<string, unknown>>

const isRecord = (value: unknown): value is Source =>
  typeof value === 'object' && value !== null && !Array.isArray(value)

/** The value at a dotted name: a literal top-level key with the exact name wins, else whole segments. */
export function valueAt(source: Source, name: string): unknown {
  if (Object.hasOwn(source, name)) return source[name]
  let current: unknown = source
  for (const segment of name.split('.')) {
    if (!isRecord(current) || !Object.hasOwn(current, segment)) return undefined
    current = current[segment]
  }
  return current
}

/** The value a field starts at: the proposed value at its name, else the shown value there. */
export function startAt(proposed: Source, shows: Source, name: string): unknown {
  const proposedValue = valueAt(proposed, name)
  return proposedValue === undefined ? valueAt(shows, name) : proposedValue
}
