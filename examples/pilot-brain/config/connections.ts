import { defineConnections, env } from 'baori'

export const connections = defineConnections({
  baori: { driver: 'baori' },
  stripe: { driver: 'webhook', secret: env('STRIPE_WEBHOOK_SECRET') },
  github: { driver: 'webhook', secret: env('GITHUB_WEBHOOK_SECRET') },
})
