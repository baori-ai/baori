const byFormat = {
  date: '2026-01-15',
  'date-time': '2026-01-15T09:30:00Z',
}

const byType = {
  string: 'example',
  integer: 1,
  number: 1.5,
  boolean: true,
}

function sampleOf(property) {
  if (property.pattern !== undefined) {
    const shape = new RegExp(property.pattern, 'u')
    return ['1.50', 'AAEC'].find((text) => shape.test(text)) ?? null
  }
  if (property.format in byFormat) return byFormat[property.format]
  const kinds = Array.isArray(property.type) ? property.type : [property.type]
  const kind = kinds.find((one) => one !== 'null')
  return kind === undefined ? { example: true } : (byType[kind] ?? null)
}

function madeRows(rows) {
  const entries = Object.entries(rows.items.properties)
  if (entries.length === 0) return []
  const one = Object.fromEntries(entries.map(([column, property]) => [column, sampleOf(property)]))
  return Array.from({ length: Math.min(2, rows.maxItems) }, () => ({ ...one }))
}

function statement(output) {
  const declared = output.examples ?? []
  if (declared.length > 0) return JSON.parse(JSON.stringify(declared[0]))
  const rows = madeRows(output.properties.rows)
  return { rows, rowCount: rows.length }
}

export default { statement }
