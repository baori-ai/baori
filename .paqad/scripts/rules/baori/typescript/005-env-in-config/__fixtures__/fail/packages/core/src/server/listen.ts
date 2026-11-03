import { config } from '../config.js'

export function port(): number {
  const fromEnv = process.env.PORT
  return fromEnv === undefined ? config.port : Number(fromEnv)
}
