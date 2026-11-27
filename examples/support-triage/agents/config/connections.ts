import { defineConnections, env } from 'baori'

export const connections = defineConnections({
  shop: { driver: 'fakes' },
  drive: { driver: 'fakes' },
  anthropic: { driver: 'anthropic', key: env('ANTHROPIC_API_KEY') },
  zendesk: { driver: 'webhook', secret: env('ZENDESK_WEBHOOK_SECRET') },
  'zendesk-tickets': {
    driver: 'zendesk',
    site: 'shoe-shop.zendesk.com',
    clientId: env('ZENDESK_CLIENT_ID'),
    clientSecret: env('ZENDESK_CLIENT_SECRET'),
  },
  slack: { driver: 'slack', key: env('SLACK_BOT_TOKEN') },
})
