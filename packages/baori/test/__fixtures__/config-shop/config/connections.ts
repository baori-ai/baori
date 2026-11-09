import { defineConnections, env } from '../../../../src/index.js'

export const connections = defineConnections({
  shop: { driver: 'fakes' },
  carrier: {
    driver: 'http',
    hosts: ['API.Carrier.example.', 'api.carrier.example:443'],
    token: env('CARRIER_TOKEN', 'sentinel-fallback-value'),
    headers: { region: 'eu', auth: env('CARRIER_AUTH') },
  },
  payments: { driver: 'fakes' },
})
