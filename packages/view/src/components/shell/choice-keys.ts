const STEPS: Readonly<Record<string, number>> = {
  ArrowRight: 1,
  ArrowDown: 1,
  ArrowLeft: -1,
  ArrowUp: -1,
}

/** Where a key moves the choice of a radio group: arrows wrap round, Home and End go to the ends. */
export const choiceAfter = (key: string, current: number, length: number): number | undefined => {
  if (key === 'Home') return 0
  if (key === 'End') return length - 1
  const step = STEPS[key]
  return step === undefined ? undefined : (current + step + length) % length
}
