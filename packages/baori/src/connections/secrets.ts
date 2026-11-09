import { isEnvRead } from './env.js'

const under = (setting: string, name: string): string =>
  setting === '' ? name : `${setting}.${name}`

/** The dotted setting of every plain value under a setting; an env() read is not plain. */
export function plainSettings(value: unknown, setting: string): string[] {
  if (value === undefined || isEnvRead(value)) return []
  if (Array.isArray(value))
    return value.flatMap((item: unknown, at) => plainSettings(item, under(setting, String(at))))
  if (typeof value === 'object' && value !== null)
    return Object.entries(value).flatMap(([name, item]) =>
      plainSettings(item, under(setting, name)),
    )
  return [setting]
}
