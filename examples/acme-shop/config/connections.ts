import { defineConnections, env } from 'baori'

export const connections = defineConnections({
  shop: { driver: 'fakes' },
  payments: { driver: 'fakes' },
  carrier: {
    driver: 'http',
    hosts: ['api.carrier.example'],
    token: env('CARRIER_TOKEN'),
  },
  anthropic: { driver: 'anthropic', key: env('ANTHROPIC_API_KEY') },
})
