import { defineConnections } from '../../../../src/index.js'

export const connections = defineConnections({
  orders: { driver: 'http', hosts: ['api.orders.example'] },
  books: { driver: 'http', hosts: ['api.books.example'] },
})
