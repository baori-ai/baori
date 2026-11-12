import { z } from 'zod'

export const Parcel = z.object({
  code: z.string().meta({ description: 'the tracking code' }),
  weight: z.number().meta({ description: 'kilograms' }),
})
