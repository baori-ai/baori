import type { Customer } from '../schemas/Customer.js'
import type { Order } from '../schemas/Order.js'

const orders: readonly Order[] = [
  { id: 'A-1001', total: 140, currency: 'EUR', status: 'delivered' },
  { id: 'A-1002', total: 40, currency: 'EUR', status: 'shipped' },
  { id: 'A-1003', total: 150, currency: 'EUR', status: 'delivered' },
  { id: 'A-1004', total: 180, currency: 'EUR', status: 'delivered' },
  { id: 'A-1005', total: 220, currency: 'EUR', status: 'delivered' },
]

const customers: readonly Customer[] = [
  { id: 'C-7', name: 'Alex Example', email: 'alex@example.com', since: '2024-03-01' },
]

const refunds: readonly { readonly customerId: string; readonly amount: number }[] = [
  { customerId: 'C-7', amount: 25 },
]

/** The Acme Shop system, in process: no network, no key. */
export const shop = {
  order(id: string): Order | undefined {
    return orders.find((order) => order.id === id)
  },
  customer(id: string): Customer | undefined {
    return customers.find((customer) => customer.id === id)
  },
  recentRefunds(customerId: string): { count: number; total: number } {
    const own = refunds.filter((refund) => refund.customerId === customerId)
    return { count: own.length, total: own.reduce((sum, refund) => sum + refund.amount, 0) }
  },
}

/** The shop system as a tool reaches it through this.connection(). */
export type Shop = typeof shop
