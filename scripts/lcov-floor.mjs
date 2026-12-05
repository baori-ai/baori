#!/usr/bin/env node
// Merges the lcov files of a suite run in shards and applies the floor each shard cannot judge alone: a line, branch or
// function counts once over all shards, hit when any shard hit it. Usage: node scripts/lcov-floor.mjs <file.lcov>...
import { readFileSync } from 'node:fs'
import process from 'node:process'

const FLOOR = 95

const add = (map, key, hits) => map.set(key, (map.get(key) ?? 0) + hits)

/**
 * How each lcov record adds to a file: its key in the kind it counts and the hits it brings. A function is keyed by its
 * line, its name and how many of that line and name came before it in the record, since one line can hold several
 * functions of one name; FNDA rows carry no line and come in the order of the record's FN rows, so the nth FNDA takes
 * the nth FN's key. record holds the record's function keys and one mark per FNDA read so far.
 */
const RECORDS = {
  DA: (file, [line, hits]) => add(file.lines, line, Number(hits)),
  BRDA: (file, parts) => add(file.branches, parts.slice(0, 3).join(','), Number(parts[3]) || 0),
  FN: (file, [line, ...name], record) => {
    const base = `${line},${name.join(',')}`
    const key = `${base},${String(record.keys.filter((one) => one.startsWith(`${base},`)).length)}`
    record.keys.push(key)
    add(file.functions, key, 0)
  },
  FNDA: (file, [hits], record) => {
    record.read.push(1)
    add(file.functions, record.keys[record.read.length - 1], Number(hits))
  },
}

const emptyFile = () => ({ lines: new Map(), branches: new Map(), functions: new Map() })

/** Adds one lcov file to the merged map of source file to its lines, branches and functions with their hits. */
export function mergeInto(merged, text) {
  let file
  let record
  for (const row of text.split('\n')) {
    const [tag, value = ''] = row.split(/:(.*)/su)
    if (tag === 'SF') {
      file = merged.get(value) ?? emptyFile()
      record = { keys: [], read: [] }
      merged.set(value, file)
    } else if (file !== undefined && tag in RECORDS) RECORDS[tag](file, value.split(','), record)
  }
  return merged
}

/** The hit and total count of one kind over every file of the merged map. */
const countOf = (merged, kind) => {
  const hits = [...merged.values()].flatMap((file) => [...file[kind].values()])
  return [hits.filter((one) => one > 0).length, hits.length]
}

/** The percent of each kind hit over all files, from the merged map. */
export function percentsOf(merged) {
  return Object.fromEntries(
    ['lines', 'branches', 'functions'].map((kind) => {
      const [hit, all] = countOf(merged, kind)
      return [kind, all === 0 ? 100 : (hit / all) * 100]
    }),
  )
}

const main = (files) => {
  if (files.length === 0) {
    process.stderr.write('Name the lcov files of every shard, such as coverage/framework-*.lcov.\n')
    return 2
  }
  const merged = files.reduce((map, file) => mergeInto(map, readFileSync(file, 'utf8')), new Map())
  const percents = percentsOf(merged)
  const below = Object.entries(percents).filter(([, percent]) => percent < FLOOR)
  for (const [kind, percent] of Object.entries(percents))
    process.stdout.write(`${kind}: ${percent.toFixed(2)}% over ${String(merged.size)} files\n`)
  for (const [kind] of below)
    process.stderr.write(`${kind} coverage is below the ${FLOOR}% floor\n`)
  return below.length === 0 ? 0 : 1
}

if (import.meta.url === `file://${process.argv[1]}`) process.exitCode = main(process.argv.slice(2))
