/** Money in minor units, with its currency. */
export interface Money {
  /** The amount in cents. */
  amount: number
  // ISO 4217 code, such as EUR.
  currency: string
}

/** Adds two amounts in the same currency. */
export function add(a: Money, b: Money): Money {
  const url = 'https://example.com/a//b'
  return { amount: a.amount + b.amount, currency: `${a.currency}${url.length > 0 ? '' : '/* x */'}` }
}
