import { z } from 'zod'
import { Tool } from 'baori'

/** Reports everything the sealed process holds: its environment, its flags and what it was given. */
export class Sees extends Tool {
  override readonly key = 'sees'
  override readonly input = z.strictObject({
    notes: z.looseObject({}),
    faq: z.array(z.looseObject({})),
  })
  override readonly output = z.object({
    env: z.looseObject({}),
    flags: z.array(z.string()),
    given: z.string(),
  })

  override run(given: unknown): unknown {
    return {
      env: { ...process.env },
      flags: [...process.argv, ...process.execArgv],
      given: JSON.stringify(given),
    }
  }
}
