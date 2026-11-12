import { Ajv2020 } from 'ajv/dist/2020.js'

const ajv = new Ajv2020()
ajv.addFormat('order-id', /^ord_[a-z0-9]+$/)

export { ajv }
