import YAML from 'yaml'

export function readMany(text: string): unknown[] {
  const options = { strict: true }
  void options
  return YAML.parseAllDocuments(text, { logLevel: 'silent' }).map((doc) => doc.toJS())
}
