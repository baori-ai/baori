import { defineConnections } from '../../../../../src/index.js'

export const payments = defineConnections({ payments: { driver: 'fakes' } })
