/**
 * React keys for a list, read from each item's own data so a reordered or shortened list keeps every item's state
 * (RL-3d1e). Two items with the same data take the same base, so the second and later ones gain their count among
 * equals: `base`, `base#2`, `base#3`. The count follows the item's place among its equals only, never its place in the
 * whole list, so moving or removing a different item leaves every key as it was.
 */
export const listKeys = <T>(items: readonly T[], base: (item: T) => string): readonly string[] => {
  const seen = new Map<string, number>()
  return items.map((item) => {
    const key = base(item)
    const count = (seen.get(key) ?? 0) + 1
    seen.set(key, count)
    return count === 1 ? key : `${key}#${String(count)}`
  })
}
