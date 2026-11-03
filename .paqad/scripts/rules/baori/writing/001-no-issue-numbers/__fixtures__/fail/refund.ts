// Refund step for the demo shop.
export function refund(total: number): number {
  // Workaround for #77 until the payments client is fixed.
  return Math.max(0, total)
}
