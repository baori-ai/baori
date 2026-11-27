import type { Order } from '../schemas/Order.js'

const placed: readonly Order[] = [
  { id: 'A-1001', total: 140, currency: 'EUR', status: 'delivered' },
  { id: 'A-1002', total: 40, currency: 'EUR', status: 'shipped' },
  { id: 'A-1003', total: 150, currency: 'EUR', status: 'delivered' },
  { id: 'A-1004', total: 180, currency: 'EUR', status: 'delivered' },
  { id: 'A-1005', total: 220, currency: 'EUR', status: 'delivered' },
]

/** The shoe shop's order book, held by the fake host: no network and no key. */
export const shop = {
  order: (id: string): Promise<Order | undefined> =>
    Promise.resolve(placed.find((order) => order.id === id)),
}

/** The order book as the order lookup reaches it through this.connection(). */
export type Shop = typeof shop
