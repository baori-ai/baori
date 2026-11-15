import { defineConnections, env } from 'baori'

export const connections = defineConnections({
  hubspot: {
    driver: 'hubspot',
    account: '12345678',
    clientId: env('HUBSPOT_CLIENT_ID'),
    clientSecret: env('HUBSPOT_CLIENT_SECRET'),
  },
  mail: { driver: 'fakes' },
  anthropic: { driver: 'anthropic', key: env('ANTHROPIC_API_KEY') },
})
