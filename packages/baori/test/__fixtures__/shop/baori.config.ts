import { defineConfig } from '../../../src/index.js'

export const config = defineConfig({
  namespace: 'com.test',
  connections: {
    shop: { tools: ['find-order', 'find-person'], hosts: ['api.shop.example', 'cdn.shop.example'] },
    far: { tools: ['far-away'], hosts: ['far.away.example'] },
    pay: {
      tools: ['pay-back', 'pay-later', 'mark-done', 'far-call', 'risky', 'misnamed'],
      hosts: ['api.pay.example'],
    },
  },
})
