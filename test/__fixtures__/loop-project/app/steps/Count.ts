import { z } from 'zod'
import { CodeStep } from 'baori'

export class Count extends CodeStep {
  override readonly key = 'count'
  override readonly output = z.object({ n: z.number() })

  override run(): { n: number } {
    return { n: 1 }
  }
}
