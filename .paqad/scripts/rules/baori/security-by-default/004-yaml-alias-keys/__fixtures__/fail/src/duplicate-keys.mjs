import YAML from 'yaml'

export function readAgent(text) {
  const options = { uniqueKeys: false }
  return YAML.parse(text, options)
}
