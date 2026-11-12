import { z } from 'zod'

export const Answer = z.object({
  text: z.string().describe('the reply sent to the customer'),
  sent: z.boolean(),
})
