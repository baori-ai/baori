import { z } from 'zod'

import { Tool, type In } from 'baori'

import { Customer } from '../../schemas/Customer.js'
import type { Shop } from '../../fakes/shop.js'

export class LookupCustomer extends Tool {
  static readonly connection = 'shop'
  readonly key = 'customer'
  readonly title = 'Look up the customer, if you can'
  readonly input = z.strictObject({ customerId: z.string() })
  readonly output = Customer

  run({ customerId }: In<this>): Promise<Customer | undefined> {
    return this.connection<Shop>('shop').customer(customerId)
  }
}
