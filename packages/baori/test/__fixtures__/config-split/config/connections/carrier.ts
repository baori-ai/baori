import { defineConnections, env } from '../../../../../src/index.js'

export const carrier = defineConnections({
  carrier: {
    driver: 'http',
    headers: { auth: env('CARRIER_AUTH'), region: 'eu' },
    token: env('CARRIER_TOKEN', 'sentinel-fallback-value'),
    hosts: ['api.carrier.example'],
  },
})
