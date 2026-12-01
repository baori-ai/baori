/** A length of time in words: `under 1 min`, `12 min`, `1 h 10 min`. */
export function duration(ms: number): string {
  const minutes = Math.floor(Math.max(0, ms) / 60_000)
  if (minutes < 1) return 'under 1 min'
  if (minutes < 60) return `${String(minutes)} min`
  return `${String(Math.floor(minutes / 60))} h ${String(minutes % 60)} min`
}

type Parts = Record<'hour' | 'minute' | 'day' | 'month' | 'year', string>

function parts(at: Date, zone: string): Parts {
  const make = (tz: string): Intl.DateTimeFormat =>
    new Intl.DateTimeFormat('en-GB', {
      timeZone: tz,
      hourCycle: 'h23',
      day: 'numeric',
      month: 'short',
      year: 'numeric',
      hour: '2-digit',
      minute: '2-digit',
    })
  let format: Intl.DateTimeFormat
  try {
    format = make(zone)
  } catch {
    format = make('UTC')
  }
  return Object.fromEntries(
    format.formatToParts(at).map((part) => [part.type, part.value]),
  ) as Parts
}

/** A moment in the given time zone: `HH:MM` on the same local day as `now`, else `D Mon HH:MM`. */
export function clock(at: Date, now: Date, zone: string): string {
  const a = parts(at, zone)
  const n = parts(now, zone)
  const time = `${a.hour}:${a.minute}`
  const sameDay = a.day === n.day && a.month === n.month && a.year === n.year
  return sameDay ? time : `${a.day} ${a.month} ${time}`
}
