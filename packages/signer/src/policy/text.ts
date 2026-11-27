/** A time in UTC ending in Z, with no fraction. */
export const utc = (date: Date): string => date.toISOString().replace(/\.\d{3}Z$/u, 'Z')

/** The error for a document that does not match the contract. */
export const mismatch = (
  what: string,
  found: readonly { path: string; message: string }[],
): Error =>
  new Error(
    `${what} does not match the contract: ${found.map((one) => `${one.path} ${one.message}`).join('; ')}. Fix it, then build again.`,
  )
