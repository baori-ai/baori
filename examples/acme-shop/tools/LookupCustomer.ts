import { z } from 'zod'

import { Tool, type In } from 'baori'

import { Customer } from '../schemas/customer.js'
import { shop } from '../systems/shop.js'

export class LookupCustomer extends Tool {
  readonly key = 'customer'
  readonly title = 'Look up the customer, if you can'
  readonly input = z.object({ customerId: z.string() })
  readonly output = Customer

  run({ customerId }: In<this>): Customer | undefined {
    return shop.customer(customerId)
  }
}
