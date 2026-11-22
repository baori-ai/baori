/** A group's count and a kind's states, as picture-measures gives them. */
export interface Measures {
  readonly groups: readonly { readonly group: string; readonly count: number }[]
  readonly kinds: readonly {
    readonly kind: string
    readonly group: string
    readonly count: number
    readonly states: readonly { readonly state: string; readonly count: number }[]
  }[]
  readonly stuck: number
  readonly unhandled: number
  readonly queued: number
  readonly joinFlags: number
}

/** A held thing waiting past its kind's stuck age. */
export interface StuckThing {
  readonly id: string
  readonly kind: string
  readonly group: string
  readonly state: string
  readonly days: number
}

/** Happenings no agent handles, counted by kind and what. */
export interface Unhandled {
  readonly kind: string
  readonly what: string
  readonly count: number
}

/** The weekly brief as data: the measures, the stuck things with kind and age in days, and the unhandled count. */
export interface BriefData {
  measures: {
    things: number
    groups: { group: string; count: number }[]
    kinds: { kind: string; count: number }[]
    queued: number
    joinFlags: number
  }
  stuck: { id: string; kind: string; days: number }[]
  unhandled: number
  text: string
}

const plural = (n: number, one: string, many: string): string =>
  `${String(n)} ${n === 1 ? one : many}`

/** The brief's lines, built from counts, kinds, ids and days only, so no person is named. */
function linesOf(data: Omit<BriefData, 'text'>): string[] {
  const { measures, stuck, unhandled } = data
  const groups = measures.groups.filter(({ count }) => count > 0)
  return [
    '# Weekly brief',
    '',
    '## The picture',
    `${plural(measures.things, 'thing', 'things')} in the picture.`,
    ...groups.map(({ group, count }) => `- ${group}: ${String(count)}`),
    ...measures.kinds.map(({ kind, count }) => `- ${kind}: ${String(count)}`),
    '',
    '## Problems',
    stuck.length === 0
      ? 'Nothing is stuck.'
      : `${plural(stuck.length, 'thing is', 'things are')} stuck.`,
    ...stuck.map(({ id, kind, days }) => `- ${kind} ${id}: ${plural(days, 'day', 'days')}`),
    `${plural(unhandled, 'happening', 'happenings')} no agent handles.`,
    `${plural(measures.joinFlags, 'join flag', 'join flags')} for a person to settle.`,
    `${plural(measures.queued, 'happening', 'happenings')} still queued for intake.`,
  ]
}

/** Writes the weekly brief from the three reads of the picture; the same reads always give the same brief. */
export function composeBrief(
  measures: Measures,
  stuck: readonly StuckThing[],
  unhandled: readonly Unhandled[],
): BriefData {
  const data = {
    measures: {
      things: measures.groups.reduce((sum, { count }) => sum + count, 0),
      groups: measures.groups.map(({ group, count }) => ({ group, count })),
      kinds: measures.kinds.map(({ kind, count }) => ({ kind, count })),
      queued: measures.queued,
      joinFlags: measures.joinFlags,
    },
    stuck: stuck.map(({ id, kind, days }) => ({ id, kind, days })),
    unhandled: unhandled.reduce((sum, { count }) => sum + count, 0),
  }
  return { ...data, text: linesOf(data).join('\n') }
}
