import * as YAML from 'yaml'

export function readDoc(text: string): unknown {
  const doc = YAML.parseDocument(text, { prettyErrors: true })
  return doc.toJS()
}
