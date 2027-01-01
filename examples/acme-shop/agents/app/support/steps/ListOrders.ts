import { z } from 'zod'

import { CodeStep } from 'baori'

/** One order on the list, by its id. */
export const ListedOrder = z.object({ id: z.string() })

export type ListedOrder = z.infer<typeof ListedOrder>

export class ListOrders extends CodeStep {
  readonly key = 'orders'
  readonly title = 'List the orders to look at'
  readonly output = z.object({ orders: z.array(ListedOrder) })

  run(): { orders: ListedOrder[] } {
    return {
      orders: [
        { id: 'A-1001' },
        { id: 'A-1002' },
        { id: 'A-1003' },
        { id: 'A-1004' },
        { id: 'A-1005' },
      ],
    }
  }
}
