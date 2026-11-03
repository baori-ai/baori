import { z } from 'zod'

import { Tool, type In } from 'baori'

import { Customer } from '../schemas/customer.js'
import { shop } from '../systems/shop.js'

export class LookupCustomer extends Tool {
  override readonly key = 'customer'
  override readonly title = 'Look up the customer, if you can'
  override readonly input = z.object({ id: z.string() })
  override readonly output = Customer

  override run({ id }: In<this>): Customer | undefined {
    return shop.customer(id)
  }
}
