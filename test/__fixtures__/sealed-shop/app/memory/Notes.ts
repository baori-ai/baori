import { z } from 'zod'
import { Memory } from 'baori'

/** What the sealed shop keeps about a customer, with one personal field. */
export class Notes extends Memory {
  override readonly key = 'notes'
  override readonly subject = 'customer'
  override readonly purpose = 'Proves the sealed child never sees the memory key or the tenant.'
  override readonly shape = z.object({
    name: z.string().max(80).optional().meta({ dataClass: 'personal' }),
    contacts: z.number().default(0),
  })
}
