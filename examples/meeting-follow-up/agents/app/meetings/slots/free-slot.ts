/** A time as Outlook writes it: a local date-time and the zone it is in. */
export interface Moment {
  readonly dateTime: string
  readonly timeZone: string
}

/** One free hour to propose. */
export interface Slot {
  readonly start: Moment
  readonly end: Moment
}

/** The part of an event the search needs, as the calendar answers it. */
interface Busy {
  readonly start: { readonly dateTime: string }
  readonly end: { readonly dateTime: string }
  readonly isCancelled?: boolean
}

const day = 86_400_000
const zone = 'UTC'
const firstHour = 9
const lastHour = 17

const two = (n: number): string => String(n).padStart(2, '0')
/** A day as text; a day that cannot be read gives none, which the input's date pattern rules out. */
const dateOf = (ms: number): string =>
  Number.isFinite(ms) ? new Date(ms).toISOString().slice(0, 10) : ''
const stamp = (date: string, hour: number): string => `${date}T${two(hour)}:00:00`
const plain = (dateTime: string): string => dateTime.slice(0, 19)

/** The Monday of the week after the one heldOn falls in, as a day number in milliseconds. */
function nextMonday(heldOn: string): number {
  const held = Date.parse(`${heldOn}T00:00:00Z`)
  const weekday = new Date(held).getUTCDay()
  return held + (((8 - weekday) % 7) + (weekday === 1 ? 7 : 0)) * day
}

/** The calendar search for the week after heldOn, Monday to Friday, with no clock read. */
export function weekAfter(heldOn: string): { startDateTime: string; endDateTime: string } {
  const monday = nextMonday(heldOn)
  return {
    startDateTime: stamp(dateOf(monday), 0),
    endDateTime: stamp(dateOf(monday + 5 * day), 0),
  }
}

/** Whether no live event overlaps the hour from start to end. */
function isFree(events: readonly Busy[], start: string, end: string): boolean {
  return events.every(
    (event) =>
      event.isCancelled === true ||
      plain(event.end.dateTime) <= start ||
      plain(event.start.dateTime) >= end,
  )
}

/** The first free hour Monday to Friday 09:00-17:00 of the week after heldOn, or none. */
export function freeSlot(answer: unknown, heldOn: string): Slot | undefined {
  const events = (answer as { value?: readonly Busy[] } | undefined)?.value ?? []
  const monday = nextMonday(heldOn)
  for (let offset = 0; offset < 5; offset += 1) {
    const date = dateOf(monday + offset * day)
    for (let hour = firstHour; hour < lastHour; hour += 1) {
      const start = stamp(date, hour)
      const end = stamp(date, hour + 1)
      if (isFree(events, start, end)) {
        return {
          start: { dateTime: start, timeZone: zone },
          end: { dateTime: end, timeZone: zone },
        }
      }
    }
  }
  return undefined
}
