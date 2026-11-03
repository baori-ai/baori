import type { Duration } from './nodes.js'

/** The units of the time verbs. */
export type Unit = 'minutes' | 'hours' | 'days' | 'weeks'

interface Spelling {
  readonly code: string
  readonly one: string
  readonly many: string
}

const spellings: Readonly<Record<Unit, Spelling>> = {
  minutes: { code: 'm', one: 'a minute', many: 'minutes' },
  hours: { code: 'h', one: 'an hour', many: 'hours' },
  days: { code: 'd', one: 'a day', many: 'days' },
  weeks: { code: 'w', one: 'a week', many: 'weeks' },
}

/** waitMinutes(10) is 10m, said as 10 minutes. */
export function duration(amount: number, unit: Unit): Duration {
  const { code, one, many } = spellings[unit]
  const words = amount === 1 ? one : `${String(amount)} ${many}`
  return { code: `${String(amount)}${code}`, words }
}

/** The words for a duration agent.yaml writes as a string: 2d is 2 days. */
export function spokenDuration(code: string): string {
  const match = /^(\d+)([mhdw])$/.exec(code)
  const unit = (Object.keys(spellings) as Unit[]).find((u) => spellings[u].code === match?.[2])
  if (match === null || unit === undefined) return code
  return duration(Number(match[1]), unit).words
}
