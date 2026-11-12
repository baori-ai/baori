import { Ajv2020 } from 'ajv/dist/2020.js'

export function runtimeAjv(): Ajv2020 {
  return new Ajv2020({ allErrors: true })
}
