import { env } from 'node:process'

export function theme(): string {
  return env.VIEW_THEME ?? 'light'
}

export const debug = process['env'].VIEW_DEBUG === '1'
