import { z } from 'zod'

import { Tool, type In } from 'baori'

import { Customer } from '../../schemas/Customer.js'
import { shop } from '../../fakes/shop.js'

export class LookupCustomer extends Tool {
  readonly key = 'customer'
  readonly title = 'Look up the customer, if you can'
  readonly input = z.object({ customerId: z.string() })
  readonly output = Customer

  run({ customerId }: In<this>): Customer | undefined {
    return shop.customer(customerId)
  }
}
