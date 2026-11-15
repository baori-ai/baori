import { defineConnections, env } from 'baori'

export const connections = defineConnections({
  'zendesk-tickets': {
    driver: 'zendesk',
    site: 'acme-shop.zendesk.com',
    clientId: env('ZENDESK_CLIENT_ID'),
    clientSecret: env('ZENDESK_CLIENT_SECRET'),
  },
})
