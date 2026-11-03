import { defineConfig } from '../../../src/index.js'

export const config = defineConfig({
  connections: { shop: { tools: ['find-order', 'find-ghost'], hosts: ['api.shop.example'] } },
})
