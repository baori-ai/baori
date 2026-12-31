#!/usr/bin/env node
// Spike S2: what a change made from the template costs, as p50 and p90, for the estimate the band shows. It reads the
// cost.json files Paqad seals in a change's evidence folder and starts nothing itself: a person runs the template five
// times and gives the five files. The table is always printed, but it is a result only over five real runs or more:
// each file sealed, of a change of its own, and not marked as a fixture.
//   node scripts/spike-s2.mjs <cost.json>...
import process from 'node:process'

import { readCosts, resultOf, tableOf } from './spike-s2/table.mjs'

try {
  const files = process.argv.slice(2)
  if (files.length === 0) throw new Error('give the cost.json file of each run.')
  const costs = readCosts(files)
  process.stdout.write(`${tableOf(costs)}\n`)
  process.stdout.write(`${resultOf(costs)}\n`)
} catch (error) {
  process.stderr.write(`spike-s2: ${error.message}\n`)
  process.exit(1)
}
