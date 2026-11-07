import { badSchedule } from '../errors/entries.js'
import type { ScheduleDraft } from './recorder.js'

const weekdays = [
  'mondays',
  'tuesdays',
  'wednesdays',
  'thursdays',
  'fridays',
  'saturdays',
  'sundays',
]
const calendar = new Set(['daily', 'weekdays', ...weekdays, 'monthlyOnLastDay'])
const two = (n: number): string => String(n).padStart(2, '0')
const whole = (n: number, low: number, high: number): boolean =>
  Number.isInteger(n) && n >= low && n <= high

function knownZone(zone: string): boolean {
  try {
    new Intl.DateTimeFormat('en', { timeZone: zone }).format(0)
    return true
  } catch {
    return false
  }
}

/** When the clock starts an agent: one verb, then at() for a calendar verb, then in(zone). */
export class Schedule {
  private readonly draft: ScheduleDraft

  constructor(draft: ScheduleDraft) {
    this.draft = draft
  }

  private verb(cadence: string): this {
    if (this.draft.cadence !== undefined) {
      throw badSchedule(`already runs ${this.draft.cadence}, so ${cadence}() cannot be added`)
    }
    this.draft.cadence = cadence
    return this
  }

  daily(): this {
    return this.verb('daily')
  }
  weekdays(): this {
    return this.verb('weekdays')
  }
  mondays(): this {
    return this.verb('mondays')
  }
  tuesdays(): this {
    return this.verb('tuesdays')
  }
  wednesdays(): this {
    return this.verb('wednesdays')
  }
  thursdays(): this {
    return this.verb('thursdays')
  }
  fridays(): this {
    return this.verb('fridays')
  }
  saturdays(): this {
    return this.verb('saturdays')
  }
  sundays(): this {
    return this.verb('sundays')
  }
  hourly(): this {
    return this.verb('hourly')
  }
  monthlyOnLastDay(): this {
    return this.verb('monthlyOnLastDay')
  }

  everyMinutes(n: number): this {
    if (!whole(n, 1, 60) || 60 % n !== 0) {
      throw badSchedule(
        `everyMinutes(${String(n)}) needs a whole number that divides 60, such as 5 or 15`,
      )
    }
    this.draft.every = n
    return this.verb('everyMinutes')
  }

  at(hour: number, minute = 0): this {
    if (!whole(hour, 0, 23) || !whole(minute, 0, 59)) {
      throw badSchedule(
        `at(${String(hour)}, ${String(minute)}) needs a whole hour from 0 to 23 and a whole minute from 0 to 59`,
      )
    }
    this.draft.hour = hour
    this.draft.minute = minute
    return this
  }

  in(zone: string): this {
    if (!knownZone(zone))
      throw badSchedule(`in('${zone}') names no time zone; use one such as 'Europe/Amsterdam'`)
    this.draft.zone = zone
    return this
  }
}

/** Refuses a schedule left without a verb, a calendar verb without at(), or at() where it means nothing. */
export function checkSchedule(draft: ScheduleDraft): void {
  const { cadence, hour } = draft
  if (cadence === undefined) throw badSchedule('has no verb; add one such as .daily().at(6)')
  if (calendar.has(cadence) && hour === undefined) {
    throw badSchedule(`runs ${cadence} but says no time; add .at(hour, minute)`)
  }
  if (!calendar.has(cadence) && hour !== undefined) {
    throw badSchedule(`runs ${cadence}, which takes no at(); remove it`)
  }
}

const cadenceWords: Readonly<Record<string, (draft: ScheduleDraft) => string>> = {
  hourly: () => 'hourly',
  everyMinutes: (draft) => `every ${String(draft.every)} minutes`,
  monthlyOnLastDay: () => 'on the last day of the month',
}

/** The schedule in words, as entries:list prints it: daily at 06:00 Europe/Amsterdam. */
export function scheduleWords(draft: ScheduleDraft): string {
  const cadence = draft.cadence ?? ''
  const head = cadenceWords[cadence]?.(draft) ?? cadence
  const time = draft.hour === undefined ? '' : ` at ${two(draft.hour)}:${two(draft.minute ?? 0)}`
  return `${head}${time} ${draft.zone ?? 'UTC'}`
}
