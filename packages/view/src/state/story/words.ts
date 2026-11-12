export const roleWords = (id: string): string =>
  id.includes('-') ? `the ${id.replace(/-/g, ' ')}` : id

export const peopleWords = (ids: readonly string[]): string => {
  const words = ids.map(roleWords)
  const last = words.at(-1)
  if (last === undefined) return 'a person'
  return words.length === 1 ? last : `${words.slice(0, -1).join(', ')} and ${last}`
}

export const capitalise = (text: string): string => text.charAt(0).toUpperCase() + text.slice(1)

export const lowerFirst = (text: string): string => text.charAt(0).toLowerCase() + text.slice(1)

export const personName = (address: string | undefined): string => {
  const local = (address ?? '').replace(/[@._-].*$/, '')
  return local === '' ? 'Someone' : capitalise(local)
}

const UNITS = new Map([
  ['s', 'second'],
  ['m', 'minute'],
  ['h', 'hour'],
  ['d', 'day'],
])

const counted = (count: number, unit: string): string =>
  `${String(count)} ${unit}${count === 1 ? '' : 's'}`

export const durationWords = (span: string | undefined): string => {
  const found = /^(\d+)([smhd])$/.exec(span ?? '')
  const unit = UNITS.get(found?.[2] ?? '')
  if (found === null || unit === undefined) return span ?? ''
  return counted(Number(found[1]), unit)
}

export const numberText = (value: number): string =>
  Number.isInteger(value) ? value.toLocaleString('en-GB') : String(value)

export const moneyWords = (value: unknown, currency: string | undefined): string => {
  const text = typeof value === 'number' ? numberText(value) : String(value)
  return currency === undefined ? text : `${text} ${currency}`
}

const SECOND = 1000
const MINUTE = 60 * SECOND
const HOUR = 60 * MINUTE
const DAY = 24 * HOUR

export const realDuration = (ms: number | undefined): string => {
  if (ms === undefined) return 'an unknown time'
  if (ms < SECOND) return `${String(ms)} ms`
  if (ms < 10 * SECOND) return `${(ms / SECOND).toFixed(1)} seconds`
  if (ms < 2 * MINUTE) return `${String(Math.round(ms / SECOND))} seconds`
  if (ms < HOUR) return counted(Math.round(ms / MINUTE), 'minute')
  if (ms < DAY) return counted(Math.round(ms / HOUR), 'hour')
  return counted(Math.round(ms / DAY), 'day')
}

export const cutNear = (text: string, limit: number): string => {
  const trimmed = text.trim()
  if (trimmed.length <= limit) return trimmed
  const cut = trimmed.slice(0, limit)
  const space = cut.lastIndexOf(' ')
  return `${space > 0 ? cut.slice(0, space) : cut}…`
}

export const quoted = (text: string): string => `“${text}”`

/** How long ago a record was last written, in whole days: today, 1 day ago, 12 days ago. */
export const daysAgoWords = (then: number, now: number): string => {
  const days = Math.max(0, Math.floor((now - then) / DAY))
  return days === 0 ? 'today' : `${counted(days, 'day')} ago`
}

/** How long a memory keeps a record after its last write, or that it keeps it until it is forgotten. */
export const keptForWords = (keepDays: number | undefined): string =>
  keepDays === undefined ? 'kept until forgotten' : `kept for ${counted(keepDays, 'day')}`
