const floorMajor = 25

/** The sentence refusing a Node below the floor, or nothing. It imports nothing, so an older Node still parses it. */
export function floorRefusal(version: string): string | undefined {
  const major = Number(version.split('.')[0])
  if (major >= floorMajor) return undefined
  return `Baori needs Node ${String(floorMajor)} or newer. This is Node ${version}.`
}
