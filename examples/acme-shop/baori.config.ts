import { defineConfig } from 'baori'

export const config = defineConfig({
  namespace: 'com.acme',
  connections: {
    shop: {
      tools: ['lookup-order', 'lookup-customer', 'recent-refunds'],
      hosts: ['api.acme-shop.example'],
    },
    payments: {
      tools: ['issue-refund', 'manual-refund'],
      hosts: ['api.payments.example'],
    },
  },
})
