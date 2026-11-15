import { defineConnections, env } from 'baori'

export const connections = defineConnections({
  hubspot: {
    driver: 'hubspot',
    account: '12345678',
    clientId: env('HUBSPOT_CLIENT_ID'),
    clientSecret: env('HUBSPOT_CLIENT_SECRET'),
  },
  mail: {
    driver: 'email',
    smtp: { host: 'smtp.example.com', port: 465, tls: 'implicit' },
    imap: { host: 'imap.example.com', port: 993, tls: 'implicit' },
    username: env('MAIL_USERNAME'),
    password: env('MAIL_PASSWORD'),
    from: 'sales@example.com',
  },
  anthropic: { driver: 'anthropic', key: env('ANTHROPIC_API_KEY') },
})
