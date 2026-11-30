import { z } from 'zod'

import { AiStep } from 'baori'

import { Cited } from '../schemas/Cited.js'
import { Reply } from '../schemas/Answer.js'

export class AnswerQuestion extends AiStep {
  readonly key = 'answer'
  readonly title = 'Answer from the handbook'
  readonly input = z.strictObject({ question: z.string(), handbook: z.array(Cited) })
  readonly output = Reply
}
