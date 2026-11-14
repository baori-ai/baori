import { defineConnections, env } from 'baori'

export const connections = defineConnections({
  calendar: {
    driver: 'calendar',
    clientId: env('CALENDAR_CLIENT_ID'),
    clientSecret: env('CALENDAR_CLIENT_SECRET'),
  },
})
