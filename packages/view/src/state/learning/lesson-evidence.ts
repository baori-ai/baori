/**
 * A lesson approval's evidence as the approval panel draws it, read from the proposal card the approval shows. Only
 * the reason, the rationale, the data, the confidence and each role with how many different people are read; any
 * other field of the card, a person's name included, is never read and so never drawn.
 */

/** The one slot a lesson approval names. */
const APPROVE_LESSONS = 'approve-lessons'

const REASON_LIMIT = 128
const RATIONALE_LIMIT = 2000
const ROLE_LIMIT = 128

/** One role and how many different people in it took part, never who. */
interface RoleCount {
  readonly role: string
  readonly people: number
}

/** The evidence of one lesson, ready to draw. */
export interface LessonEvidence {
  readonly reason: string
  readonly rationale: string
  readonly data: readonly (readonly [string, string])[]
  readonly confidence: string
  readonly roles: readonly RoleCount[]
}

/** The evidence block's words, the same wherever it is drawn. */
export const EVIDENCE_WORDS = {
  title: 'Why Momo proposes this',
  reason: 'Reason',
  rationale: 'Rationale',
  data: 'Data',
  confidence: 'Confidence',
  roles: 'Who took part',
  noData: 'No numbers came with this lesson.',
  noRoles: 'No people took part.',
  missing: 'This lesson came without its evidence, so it cannot be judged here.',
} as const

/** isLessonApproval says whether an approval is a lesson's: it names the approve-lessons slot. */
export const isLessonApproval = (approvers: readonly string[]): boolean =>
  approvers.includes(APPROVE_LESSONS)

const isRecord = (value: unknown): value is Readonly<Record<string, unknown>> =>
  typeof value === 'object' && value !== null && !Array.isArray(value)

const textOf = (value: unknown, limit: number): string =>
  typeof value === 'string' ? value.trim().slice(0, limit) : ''

const numberText = (value: number): string => String(Math.round(value * 100) / 100)

const dataOf = (value: unknown): readonly (readonly [string, string])[] =>
  isRecord(value)
    ? Object.entries(value)
        .filter((pair): pair is [string, number] => Number.isFinite(pair[1]))
        .map(([name, n]) => [name.slice(0, ROLE_LIMIT), numberText(n)] as const)
    : []

const roleOf = (value: unknown): RoleCount | undefined => {
  if (!isRecord(value)) return undefined
  const role = textOf(value.role, ROLE_LIMIT)
  const people = value.people
  return role !== '' && typeof people === 'number' && Number.isInteger(people) && people >= 1
    ? { role, people }
    : undefined
}

const rolesOf = (value: unknown): readonly RoleCount[] =>
  Array.isArray(value)
    ? value.map(roleOf).filter((role): role is RoleCount => role !== undefined)
    : []

/** confidenceText writes a confidence between zero and one as a whole percentage. */
export const confidenceText = (value: unknown): string =>
  typeof value === 'number' && value >= 0 && value <= 1
    ? `${String(Math.round(value * 100))}%`
    : 'not given'

/** peopleText says how many different people, never who. */
export const peopleText = (people: number): string =>
  people === 1 ? '1 person' : `${String(people)} people`

/** lessonEvidence reads the evidence a proposal card shows, or nothing when the card holds no evidence. */
export const lessonEvidence = (
  shows: Readonly<Record<string, unknown>>,
): LessonEvidence | undefined => {
  const evidence = shows.evidence
  if (!isRecord(evidence)) return undefined
  const reason = textOf(evidence.reason, REASON_LIMIT)
  if (reason === '') return undefined
  return {
    reason,
    rationale: textOf(evidence.rationale, RATIONALE_LIMIT),
    data: dataOf(evidence.data),
    confidence: confidenceText(shows.confidence),
    roles: rolesOf(evidence.roles),
  }
}

/**
 * cardWithoutShows is the approval the answer card draws for a lesson: its shown values left out, since the
 * evidence block draws the card and the generic values would draw every field of it.
 */
export const cardWithoutShows = <T extends { readonly shows: Readonly<Record<string, unknown>> }>(
  approval: T,
): T => ({ ...approval, shows: {} })
