import { Ajv2020 } from 'ajv/dist/2020.js'
import addFormats from 'ajv-formats'

const ajv = new Ajv2020()
addFormats(ajv, { mode: 'fast', formats: ['date-time', 'uri'] })

export { ajv }
