import Ajv from 'ajv'
import withFormats from 'ajv-formats'

const ajv = new Ajv()
withFormats(ajv, { mode: 'fast' })

export { ajv }
