import { parse } from 'yaml'

export function readAgent(file: string, text: string): unknown {
  try {
    return parse(text)
  } catch (error) {
    const [at] = (error as { linePos?: { line: number; col: number }[] }).linePos ?? []
    throw declarationError(file, at?.line, at?.col)
  }
}
