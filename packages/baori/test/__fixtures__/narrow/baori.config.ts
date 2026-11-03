import { defineConfig } from '../../../src/index.js'

export const config = defineConfig({
  connections: { shop: { tools: ['find-order'], hosts: ['api.shop.example', 'cdn.shop.example'] } },
})
