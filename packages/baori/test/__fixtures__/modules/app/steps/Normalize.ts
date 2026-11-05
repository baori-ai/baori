import { z } from 'zod'

import { CodeStep } from '../../../../../src/index.js'

export class Normalize extends CodeStep {
  override readonly key = 'text'
  override readonly input = z.object({ note: z.string() })
  override readonly output = z.object({ text: z.string() })
}
