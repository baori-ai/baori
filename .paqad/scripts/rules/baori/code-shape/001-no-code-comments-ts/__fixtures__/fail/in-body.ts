export function total(prices: number[]): number {
  // Sum the prices first, then round.
  const sum = prices.reduce((a, b) => a + b, 0)
  return Math.round(sum)
}

export const double = (n: number): number => {
  /* Twice the input. */
  return n * 2
}
