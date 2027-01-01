/** Runs a check with this computer set to a time zone, and puts the old zone back. */
export const inZone = (zone: string, check: () => void): void => {
  const before = process.env.TZ
  process.env.TZ = zone
  try {
    check()
  } finally {
    if (before === undefined) delete process.env.TZ
    else process.env.TZ = before
  }
}
