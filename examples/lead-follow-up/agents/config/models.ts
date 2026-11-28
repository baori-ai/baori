import { defineModels } from 'baori'

export const models = defineModels({
  cheap: [
    {
      model: 'anthropic:claude-haiku-4-5-20251001',
      price: { in: 0.95, out: 4.6, currency: 'EUR' },
    },
  ],
})
