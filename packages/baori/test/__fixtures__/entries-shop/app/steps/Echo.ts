import { z } from 'zod'

import { CodeStep } from '../../../../../src/index.js'

export class Echo extends CodeStep {
  override readonly key = 'echo'
  override readonly output = z.object({ said: z.string() })
}
