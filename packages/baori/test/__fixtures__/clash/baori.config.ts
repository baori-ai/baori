import { defineConfig } from '../../../src/index.js'

export const config = defineConfig({
  connections: { pay: { tools: ['pay-back'], hosts: ['api.other.example'] } },
})
