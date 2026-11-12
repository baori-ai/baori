import { writeFileSync } from 'node:fs'

const stamp = new Date(0).toISOString()
const target = 'stamp.txt'

writeFileSync(target, stamp)
