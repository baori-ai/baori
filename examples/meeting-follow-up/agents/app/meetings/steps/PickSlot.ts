import { z } from 'zod'

import { CodeStep } from 'baori'

import { freeSlot } from '../slots/free-slot.js'

const moment = z.object({ dateTime: z.string(), timeZone: z.string() })
const Picked = z.object({ found: z.boolean(), start: moment, end: moment })

export class PickSlot extends CodeStep {
  readonly key = 'slot'
  readonly title = 'Pick the first free hour of the week after the meeting'
  readonly output = Picked

  run({ events, heldOn }: { events: unknown; heldOn: string }): z.infer<typeof Picked> {
    const slot = freeSlot(events, heldOn)
    const none = { dateTime: '', timeZone: '' }
    return { found: slot !== undefined, start: slot?.start ?? none, end: slot?.end ?? none }
  }
}
