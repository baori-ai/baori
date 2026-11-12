import { parse as parseYaml } from 'yaml'

export function readAgent(file: string, text: string): unknown {
  try {
    return parseYaml(text)
  } catch {
    throw new Error('agent file is not valid')
  }
}
