import YAML from 'yaml'

export function readSpec(file: string, text: string): unknown {
  try {
    return YAML.parseDocument(text).toJS()
  } catch (error) {
    throw unreadable(file, (error as { linePos?: unknown }).linePos)
  }
}
