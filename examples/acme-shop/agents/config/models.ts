import { defineModels } from 'baori'

const haiku = {
  model: 'anthropic:claude-haiku-4-5-20251001',
  price: { in: 0.95, out: 4.6, currency: 'EUR' },
}

export const models = defineModels({
  cheap: [haiku],
  strong: [
    {
      model: 'anthropic:claude-sonnet-4-5-20250929',
      price: { in: 2.8, out: 14, currency: 'EUR' },
    },
    haiku,
  ],
})
