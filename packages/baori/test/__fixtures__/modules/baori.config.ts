import { defineConfig } from '../../../src/index.js'

export const config = defineConfig({
  namespace: 'com.test',
  connections: {
    orders: { tools: ['find-order'], hosts: ['api.orders.example'] },
    books: { tools: ['post-entry'], hosts: ['api.books.example'] },
  },
})
