import { z } from 'zod'

import { Tool } from '../../../../../src/index.js'

export class FindPerson extends Tool {
  static override readonly connection = 'shop'
  override readonly key = 'person'
  override readonly tries = 4
  override readonly backoff = [2]
  override readonly timeout = '3s'
  override readonly input = z.strictObject({ personId: z.string() })
  override readonly output = z.object({
    id: z.string(),
    name: z.string().meta({ dataClass: 'personal' }),
  })
}
