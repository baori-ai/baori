/**
 * A CSS duration as milliseconds. The built styles write 2000ms as 2s, so a token read from the
 * page is in either unit; a bare number is taken as milliseconds.
 */
export const durationMs = (text: string): number => {
  const value = text.trim()
  const amount = Number.parseFloat(value)
  return value.endsWith('s') && !value.endsWith('ms') ? amount * 1000 : amount
}
