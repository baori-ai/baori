import { Ajv2020 } from 'ajv/dist/2020.js'
import addFormats from 'ajv-formats'

const vendorKeys = (schema: unknown, found = new Set<string>()): Set<string> => {
  if (Array.isArray(schema)) {
    for (const item of schema) vendorKeys(item, found)
  } else if (typeof schema === 'object' && schema !== null) {
    for (const [key, value] of Object.entries(schema)) {
      if (key.startsWith('x-')) found.add(key)
      vendorKeys(value, found)
    }
  }
  return found
}

export function runtimeAjv(schema: object): Ajv2020 {
  const ajv = new Ajv2020({ allowUnionTypes: true, strictTypes: false })
  addFormats.default(ajv, {
    mode: 'fast',
    formats: [
      'int32',
      'int64',
      'float',
      'double',
      'byte',
      'binary',
      'password',
      'date',
      'time',
      'date-time',
      'duration',
      'email',
      'hostname',
      'ipv4',
      'ipv6',
      'uri',
      'uri-reference',
      'uri-template',
      'uuid',
      'regex',
      'json-pointer',
      'relative-json-pointer',
    ],
  })
  ajv.addKeyword({ keyword: 'dataClass', schemaType: 'string', valid: true })
  ajv.addKeyword({ keyword: 'untrusted', schemaType: 'boolean', valid: true })
  ajv.addKeyword('example')
  for (const key of vendorKeys(schema)) ajv.addKeyword(key)
  return ajv
}
