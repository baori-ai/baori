import { config } from './config.js'

export function describe(): string {
  const note = 'reads process.env through config'
  return `${note}: port ${String(config.port)}`
}
