import { Ajv2020 } from 'ajv/dist/2020.js'

export function makeAjv(): Ajv2020 {
  const ajv = new Ajv2020({ allowUnionTypes: true })
  ajv.addKeyword({ keyword: 'dataClass', schemaType: 'string', valid: true })
  return ajv
}
