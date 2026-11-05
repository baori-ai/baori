import { z } from 'zod'

/** A customer of the shop; name and email are personal data. */
export const Customer = z.object({
  id: z.string(),
  name: z.string().meta({ dataClass: 'personal' }),
  email: z.string().meta({ dataClass: 'personal' }),
  since: z.string(),
})

export type Customer = z.infer<typeof Customer>
