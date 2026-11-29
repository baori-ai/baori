import { defineConnections, env } from 'baori'

export const connections = defineConnections({
  outlook: {
    driver: 'microsoft-365',
    clientId: env('MICROSOFT_365_CLIENT_ID'),
    clientSecret: env('MICROSOFT_365_CLIENT_SECRET'),
  },
  teams: {
    driver: 'teams',
    tenant: env('TEAMS_TENANT_ID'),
    clientId: env('TEAMS_APP_ID'),
    clientSecret: env('TEAMS_APP_PASSWORD'),
  },
  anthropic: { driver: 'anthropic', key: env('ANTHROPIC_API_KEY') },
})
