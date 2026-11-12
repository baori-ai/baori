import { z } from 'zod'

export const ScheduleInput = z.object({
  when: z.date(),
  seats: z.set(z.string()),
})
