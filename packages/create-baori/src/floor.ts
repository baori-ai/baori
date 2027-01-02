const floorMajor = 26

/**
 * The sentence baori itself refuses a Node below the floor with, or nothing. It is written here too because an older
 * Node cannot always find or load the installed baori package; a test holds the two sentences equal.
 */
export function floorRefusal(version: string): string | undefined {
  const major = Number(version.split('.')[0])
  if (major >= floorMajor) return undefined
  return `Baori needs Node ${String(floorMajor)} or newer. This is Node ${version}.`
}
