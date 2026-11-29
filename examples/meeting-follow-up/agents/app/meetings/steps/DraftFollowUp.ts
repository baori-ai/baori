import { z } from 'zod'

import { AiStep } from 'baori'

import { Draft } from '../schemas/Meeting.js'

export class DraftFollowUp extends AiStep {
  readonly key = 'draft'
  readonly title = 'Draft a short follow-up email to the attendees'
  readonly input = z.strictObject({ notes: z.string(), attendees: z.array(z.string()) })
  readonly output = Draft
}
