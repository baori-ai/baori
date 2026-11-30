/** Text from Paqad's files is printed as inert text: control characters, and so escape sequences, are dropped. */
// eslint-disable-next-line no-control-regex -- matching control characters is the point: they are what gets dropped
const CONTROL = /[\u0000-\u001f\u007f-\u009f]/gu

export const inert = (text: string): string => text.replace(CONTROL, ' ')

export const isObject = (value: unknown): value is Record<string, unknown> =>
  typeof value === 'object' && value !== null && !Array.isArray(value)

export const isNumber = (value: unknown): value is number =>
  typeof value === 'number' && Number.isFinite(value) && value >= 0

/** A UTC time string of a Paqad file as a Date, or null. */
export function toDate(value: unknown): Date | null {
  if (typeof value !== 'string') return null
  const ms = Date.parse(value)
  return Number.isNaN(ms) ? null : new Date(ms)
}

export function parseJson(text: string): unknown {
  try {
    return JSON.parse(text) as unknown
  } catch {
    return undefined
  }
}
