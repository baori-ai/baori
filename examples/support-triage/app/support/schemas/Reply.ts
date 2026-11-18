import { z } from 'zod'

/** A reply to the customer. */
export const Reply = z.object({ text: z.string() })
