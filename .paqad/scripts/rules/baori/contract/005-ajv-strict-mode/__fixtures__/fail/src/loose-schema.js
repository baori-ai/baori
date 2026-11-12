const Ajv = require('ajv')

const options = { strictSchema: false, allowUnionTypes: true }
const ajv = new Ajv(options)

module.exports = { ajv }
