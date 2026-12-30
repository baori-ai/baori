import { z } from 'zod'
import { CodeStep } from 'baori'

export class Gather extends CodeStep {
  override readonly key = 'batch'
  override readonly output = z.object({ words: z.array(z.string()), size: z.number() })

  override run(): { words: string[]; size: number } {
    return { words: ['a', 'b'], size: 2 }
  }
}
