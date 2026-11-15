const values = {
  string: 'example',
  integer: 1,
  number: 1.5,
  boolean: true,
}

const formats = {
  date: '2026-01-15',
  'date-time': '2026-01-15T09:30:00Z',
  uuid: '00000000-0000-4000-8000-000000000001',
}

function valueOf(column) {
  const type = [column.type].flat().find((one) => one !== 'null')
  if (type === undefined) return { example: true }
  return formats[column.format] ?? values[type] ?? null
}

function generated(rows) {
  const columns = Object.entries(rows.items.properties)
  const row = Object.fromEntries(columns.map(([name, column]) => [name, valueOf(column)]))
  return columns.length === 0 ? [] : [row, { ...row }].slice(0, rows.maxItems)
}

function statement(output) {
  const { examples = [], properties } = output
  if (examples.length > 0) return JSON.parse(JSON.stringify(examples[0]))
  const rows = generated(properties.rows)
  return { rows, rowCount: rows.length }
}

export default { statement }
