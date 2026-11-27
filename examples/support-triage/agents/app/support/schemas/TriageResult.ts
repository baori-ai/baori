import { z } from 'zod'

/** What the triage agent did with a mail: the reply it sent, and whether the owner was asked to look first. */
export const TriageResult = z.object({
  reply: z.string(),
  secondContact: z.boolean(),
})
