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

const settledValue = (text: string): unknown => {
  const trimmed = text.trim()
  if (trimmed === 'true' || trimmed === 'false') return trimmed === 'true'
  return asValue(text)
}

/** The output a person gives for a write that happened: one value per needed field, numbers and yes or no read. */
export const settledOutput = (typed: Typed): Readonly<Record<string, unknown>> =>
  Object.fromEntries(
    Object.entries(typed).map(([field, text]): [string, unknown] => [field, settledValue(text)]),
  )

interface AnswerParts {
  readonly id: string
  readonly revision: number
  readonly decision: string
  readonly change: Readonly<Record<string, unknown>>
  readonly comment?: string
  readonly by: string
}

export const answerKey = ({ id, revision, decision, change, comment, by }: AnswerParts): string =>
  JSON.stringify([id, revision, decision, change, comment, by])

export const fieldText = (value: unknown): string =>
  typeof value === 'string' ? value : JSON.stringify(value)
