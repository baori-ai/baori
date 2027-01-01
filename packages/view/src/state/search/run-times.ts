/** When a run started, split where a narrow page may wrap it: the date and minute, then the time zone. */
export interface StartTime {
  readonly time: string
  readonly zone: string
}

/** The locale is fixed, so a start reads the same on every computer; only the zone is the viewer's. */
const partsOf = (at: Date): ReadonlyMap<string, string> =>
  new Map(
    new Intl.DateTimeFormat('en-GB', {
      year: 'numeric',
      month: '2-digit',
      day: '2-digit',
      hour: '2-digit',
      minute: '2-digit',
      hourCycle: 'h23',
      timeZoneName: 'short',
    })
      .formatToParts(at)
      .map(({ type, value }) => [type, value]),
  )

/** A run's start in the viewer's own zone; undefined when it cannot be read. */
export const startTime = (created: string): StartTime | undefined => {
  const at = Date.parse(created)
  if (Number.isNaN(at)) return undefined
  const parts = partsOf(new Date(at))
  const part = (type: string): string => parts.get(type) ?? ''
  return {
    time: `${part('year')}-${part('month')}-${part('day')} ${part('hour')}:${part('minute')}`,
    zone: part('timeZoneName'),
  }
}

/** A run's start with its zone, the one form the table, the drawer and the run picker show. */
export const startedAt = (created: string): string => {
  const start = startTime(created)
  return start === undefined ? 'not recorded' : `${start.time} ${start.zone}`
}

/** The time choices, each mapped onto the guard search's from filter. */
export const TIME_CHOICES = [
  { id: '', label: 'Any time', days: 0 },
  { id: 'today', label: 'Today', days: 1 },
  { id: 'week', label: 'Last 7 days', days: 7 },
  { id: 'month', label: 'Last 30 days', days: 30 },
] as const

export type TimeChoice = (typeof TIME_CHOICES)[number]['id']

/**
 * The from filter of a time choice: the viewer's midnight today, or of that many calendar days back; empty for any
 * time. It counts days, not hours, as a day the clocks change is 23 or 25 hours long.
 */
export const fromOf = (choice: TimeChoice, now: Date): string => {
  const found = TIME_CHOICES.find(({ id }) => id === choice)
  if (found === undefined || found.days === 0) return ''
  const day = now.getDate() - (found.days - 1)
  return new Date(now.getFullYear(), now.getMonth(), day).toISOString()
}

/** What the Time box shows for a from filter: one of its own choices, or the start in words when it is none. */
export interface TimeShown {
  readonly choice: TimeChoice | 'since'
  readonly since?: string
}

/** A from filter is never shown as Any time: a link or a page left open past midnight may hold any start. */
export const timeShown = (from: string, now: Date): TimeShown => {
  if (from === '') return { choice: '' }
  const at = Date.parse(from)
  const found = TIME_CHOICES.find(({ id }) => id !== '' && Date.parse(fromOf(id, now)) === at)
  if (found !== undefined) return { choice: found.id }
  return { choice: 'since', since: `Since ${Number.isNaN(at) ? from : startedAt(from)}` }
}
