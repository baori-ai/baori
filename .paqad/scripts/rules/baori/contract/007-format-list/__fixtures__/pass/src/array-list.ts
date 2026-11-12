import Ajv from 'ajv'
import addFormats from 'ajv-formats'

const ajv = new Ajv()
addFormats.default(ajv, ['date-time', 'email'])

export { ajv }
