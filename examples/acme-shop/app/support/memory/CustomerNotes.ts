import { z } from 'zod'
import { Memory } from 'baori'

/** What the refund agent knows about a returning customer, so nobody gets the same answer twice. */
export class CustomerNotes extends Memory {
  override readonly key = 'customerNotes'
  override readonly subject = 'customer'
  override readonly purpose = 'Knows a returning customer between tickets.'
  override readonly keepDays = 365
  override readonly shape = z.object({
    lastTopic: z.string().max(200).optional(),
    contacts: z.number().default(0),
  })
}
