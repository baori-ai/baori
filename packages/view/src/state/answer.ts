export type Typed = Readonly<Record<string, string>>

const asValue = (text: string): unknown => {
  const trimmed = text.trim()
  return trimmed !== '' && Number.isFinite(Number(trimmed)) ? Number(trimmed) : text
}

/** What a person typed that differs from what was proposed. It may hold what the guard will refuse. */
export function changeOf(
  typed: Typed,
  proposed: Readonly<Record<string, unknown>>,
): Readonly<Record<string, unknown>> {
  return Object.fromEntries(
    Object.entries(typed)
      .map(([field, text]): [string, unknown] => [field, asValue(text)])
      .filter(([field, value]) => value !== proposed[field]),
  )
}

export const answerKey = (
  revision: number,
  decision: string,
  change: Readonly<Record<string, unknown>>,
): string => JSON.stringify([revision, decision, change])

export const fieldText = (value: unknown): string =>
  typeof value === 'string' ? value : JSON.stringify(value)
