import { z } from 'zod'

import { AiStep } from 'baori'

import { Draft } from '../schemas/Lead.js'

export class DraftFollowUp extends AiStep {
  readonly key = 'draft'
  readonly title = 'Draft a short follow-up to the lead'
  readonly input = z.strictObject({ name: z.string(), message: z.string() })
  readonly output = Draft
}
