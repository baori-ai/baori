import { defineConnections } from '../../../../src/index.js'

export const connections = defineConnections({
  shop: { driver: 'http', hosts: ['api.shop.example', 'cdn.shop.example'] },
  far: { driver: 'http', hosts: ['far.away.example'] },
  pay: { driver: 'http', hosts: ['api.pay.example'] },
})
