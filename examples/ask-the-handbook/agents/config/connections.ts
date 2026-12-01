import { defineConnections, env } from 'baori'

export const connections = defineConnections({
  sharepoint: {
    driver: 'sharepoint',
    tenant: env('SHAREPOINT_TENANT'),
    clientId: env('SHAREPOINT_CLIENT_ID'),
    clientSecret: env('SHAREPOINT_CLIENT_SECRET'),
    site: 'contoso.sharepoint.com',
  },
  slack: { driver: 'slack', key: env('SLACK_BOT_TOKEN') },
  anthropic: { driver: 'anthropic', key: env('ANTHROPIC_API_KEY') },
})
