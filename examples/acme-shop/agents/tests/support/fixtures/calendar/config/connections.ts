import { defineConnections, env } from 'baori'

export const connections = defineConnections({
  calendar: {
    driver: 'google-workspace',
    clientId: env('GOOGLE_WORKSPACE_CLIENT_ID'),
    clientSecret: env('GOOGLE_WORKSPACE_CLIENT_SECRET'),
  },
})
