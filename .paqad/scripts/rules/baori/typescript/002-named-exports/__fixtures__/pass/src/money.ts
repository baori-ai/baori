export interface Money {
  amount: number
  currency: string
}

export const zero = (currency: string): Money => ({ amount: 0, currency })

export function add(a: Money, b: Money): Money {
  return { amount: a.amount + b.amount, currency: a.currency }
}

const template = `export default ${'x'}`
export { template }
