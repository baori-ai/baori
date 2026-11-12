import Ajv from 'ajv'

const ajv = new Ajv({ allErrors: true })

export const checkWebhook = ajv.compile({ type: 'object' })
