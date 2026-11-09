import { defineConnections, env } from 'baori'

export const connections = defineConnections({
  carrier: { driver: 'http', hosts: ['api.carrier.example'], token: env('CARRIER_TOKEN') },
})
