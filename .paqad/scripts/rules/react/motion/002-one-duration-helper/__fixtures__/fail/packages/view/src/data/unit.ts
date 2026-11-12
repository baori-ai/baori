const UNIT = /^([\d.]+)(ms|s)$/

export const split = (text: string): readonly [number, string] | undefined => {
  const found = UNIT.exec(text)
  return found ? [Number(found[1]), found[2] ?? ''] : undefined
}
