import { DatabaseSync } from 'node:sqlite'
import { z } from 'zod'

import { Tool } from '../../../../../src/index.js'

export class KeepsIt extends Tool {
  override readonly input = z.strictObject({})
  override readonly output = z.object({ kept: z.boolean() })

  override run(): { kept: boolean } {
    new DatabaseSync(':memory:').close()
    return { kept: true }
  }
}
