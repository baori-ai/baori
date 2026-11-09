import { defineConnections } from '../../../../src/index.js'

export const connections = defineConnections({
  pay: { driver: 'http', hosts: ['api.other.example'] },
})
