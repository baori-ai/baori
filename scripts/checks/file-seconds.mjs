// A reporter of node --test: one line for each test file with the seconds it took, as it ends. The spec reporter gives
// only the seconds of each test and prints the files in name order, so a log could not say how long a file ran beside
// others. scripts/checks/weights.json is read from these lines.
import { relative } from 'node:path'
import process from 'node:process'

export default async function* fileSeconds(source) {
  for await (const { type, data } of source)
    if (type === 'test:summary' && data.file !== undefined)
      yield `[seconds] ${String(Math.ceil(data.duration_ms / 1000))} ${relative(process.cwd(), data.file)}\n`
}
