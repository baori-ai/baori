import { writeFileSync } from 'node:fs'

const rows = [{ id: 1 }, { id: 2 }]
const body = JSON.stringify(rows)

writeFileSync('seed.json', body)
