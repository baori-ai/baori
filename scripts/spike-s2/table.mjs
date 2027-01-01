// The p50 and p90 table of spike S2 over Paqad cost files, and what makes it a result.
import { readFileSync } from 'node:fs'

/** How many real runs of the template the estimate needs. */
const REAL_RUNS = 5

const MINUTE_MS = 60_000

const numberOf = (value, file, name) => {
  if (typeof value !== 'number' || !Number.isFinite(value) || value < 0)
    throw new Error(`${file} has no ${name}, so it is not a cost file of Paqad.`)
  return value
}

const costOf = (file) => {
  const read = JSON.parse(readFileSync(file, 'utf8'))
  if (read.schema !== 'paqad.cost/1') throw new Error(`${file} is not a cost file of Paqad.`)
  const { from, to, sealed } = read.window ?? {}
  return {
    change: read.change,
    real: sealed === true && read.fixture !== true,
    minutes: numberOf((Date.parse(to) - Date.parse(from)) / MINUTE_MS, file, 'start and end'),
    tokens: numberOf(read.tokens?.total, file, 'total of tokens'),
    usd: numberOf(read.usd, file, 'amount in USD'),
  }
}

/** Reads each cost file, and refuses one that is not Paqad's or lacks a number the table needs. */
export const readCosts = (files) => files.map(costOf)

/** The value at or under which p percent of the values lie, by nearest rank, so it is always one that was seen. */
const percentile = (values, p) => {
  const sorted = [...values].sort((a, b) => a - b)
  return sorted[Math.max(Math.ceil((p / 100) * sorted.length), 1) - 1]
}

const ROWS = [
  ['Minutes', 'minutes', (value) => value.toFixed(1)],
  ['Tokens', 'tokens', (value) => String(value)],
  ['USD at API prices', 'usd', (value) => value.toFixed(2)],
]

/** The table of p50 and p90 over every file given. */
export const tableOf = (costs) =>
  [
    `| Over ${costs.length} runs | p50 | p90 |`,
    '| --- | --- | --- |',
    ...ROWS.map(([name, key, said]) => {
      const values = costs.map((one) => one[key])
      return `| ${name} | ${said(percentile(values, 50))} | ${said(percentile(values, 90))} |`
    }),
  ].join('\n')

/** Says the table is a result, or refuses it: every file must be a sealed run of a change of its own, five or more. */
export const resultOf = (costs) => {
  const real = new Set(costs.filter((one) => one.real).map((one) => one.change))
  if (real.size < REAL_RUNS || real.size !== costs.length)
    throw new Error(
      `this is no result: ${real.size} of the ${costs.length} files are sealed real runs of a change of their own, and S2 needs only such files, at least ${REAL_RUNS}.`,
    )
  return `S2 result: p50 and p90 over ${real.size} real runs.`
}
