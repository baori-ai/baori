/**
 * Text from Paqad's files is printed as inert text: control characters, and so escape sequences, are dropped, and so
 * are the format characters that reorder or hide text.
 */
// eslint-disable-next-line no-control-regex -- matching control characters is the point: they are what gets dropped
const CONTROL = /[\u0000-\u001f\u007f-\u009f]/gu

/**
 * Unicode format characters that reorder or hide text in a terminal: the bidi embeddings and overrides (U+202A to
 * U+202E), isolates (U+2066 to U+2069) and marks (U+200E, U+200F), and the zero-width characters (U+200B to U+200D,
 * U+2060, U+FEFF). They are removed, not replaced, so the visible text reads as it is stored.
 */
const FORMAT = /[\u200b-\u200f\u202a-\u202e\u2060\u2066-\u2069\ufeff]/gu

export const inert = (text: string): string => text.replace(CONTROL, ' ').replace(FORMAT, '')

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
