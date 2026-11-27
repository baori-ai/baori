import { z } from 'zod'
import { Memory } from 'baori'

/** The desk's notebook: what it knows about a customer who wrote before. */
export class CustomerNotes extends Memory {
  override readonly key = 'customerNotes'
  override readonly subject = 'customer'
  override readonly purpose = 'Knows a customer who writes to the desk again.'
  override readonly keepDays = 365
  override readonly shape = z.object({
    lastTopic: z.string().max(200).optional(),
    contacts: z.number().default(0),
  })
}
