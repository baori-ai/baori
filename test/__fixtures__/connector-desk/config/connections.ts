import { defineConnections, env } from 'baori'

export const connections = defineConnections({
  tracker: {
    driver: 'mcp',
    url: 'https://mcp.tracker.example/mcp',
    token: env('TRACKER_TOKEN'),
    read: ['search-issues'],
  },
  desk: { driver: 'openapi', spec: 'specs/desk.json' },
})
