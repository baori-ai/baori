// The raw coverage V8 writes for each process of a test run, kept small enough to hand from one runner to another. Only
// the scripts of the package's own src folder stay, each source map is kept once, and no source text goes along: what
// is handed on is paths, positions and counts.
import { createHash } from 'node:crypto'
import { mkdirSync, readdirSync, readFileSync, writeFileSync } from 'node:fs'
import { join } from 'node:path'
import { pathToFileURL } from 'node:url'

const RAW_FILE = /^coverage-\d+-\d{13}-\d+\.json$/u
const MANIFEST = 'slice.json'
const MAPS = 'maps.json'
const FILES = 'files.jsonl'

const parsed = (text) => {
  try {
    return JSON.parse(text)
  } catch {
    return undefined
  }
}

const withoutSource = (map) => ({ ...map, data: { ...map.data, sourcesContent: undefined } })

const mapsOf = (cache, scripts) =>
  scripts.flatMap(({ url }) => (cache[url]?.data ? [[url, withoutSource(cache[url])]] : []))

/** The sources a file V8 left half written still names. */
const namedIn = (text, source) => {
  const urls = [...text.matchAll(/"url":"([^"]+)"/gu)].map((match) => match[1])
  return urls.filter((url) => url.startsWith(source))
}

/**
 * Reads a folder of raw coverage. A process killed while it wrote leaves a half written file, which Node refuses the
 * whole report for. It is left out and named here, unless it holds a source no other process loaded: dropping that one
 * would hide untested code, so the read fails.
 */
export function readRaw(folder, workspace) {
  const source = pathToFileURL(join(workspace, 'src/')).href
  const files = []
  const broken = []
  const seen = new Set()
  for (const name of readdirSync(folder).filter((one) => RAW_FILE.test(one))) {
    const text = readFileSync(join(folder, name), 'utf8')
    const raw = parsed(text)
    if (raw === undefined) {
      broken.push({ name, sources: namedIn(text, source) })
      continue
    }
    const result = raw.result.filter(({ url }) => url.startsWith(source))
    for (const { url } of result) seen.add(url)
    if (result.length > 0)
      files.push({ name, result, maps: mapsOf(raw['source-map-cache'] ?? {}, result) })
  }
  const lost = broken.flatMap(({ sources }) => sources).filter((url) => !seen.has(url))
  if (lost.length > 0)
    throw new Error(
      `Only a half written coverage file holds ${[...new Set(lost)].join(', ')}, so its coverage is not known. Run the suite again.`,
    )
  return { files, broken: broken.map(({ name }) => name) }
}

/** Writes one slice's coverage into a folder: its files, its source maps and what it is a slice of. */
export function writeSlice(folder, { index, total }, files) {
  mkdirSync(folder, { recursive: true })
  const maps = {}
  const lines = files.map(({ name, result, maps: own }) => {
    const named = own.map(([url, map]) => {
      const text = JSON.stringify(map)
      const key = createHash('sha256').update(text).digest('hex').slice(0, 16)
      maps[key] ??= map
      return [url, key]
    })
    return JSON.stringify({ name, result, maps: named })
  })
  writeFileSync(join(folder, FILES), lines.join('\n'))
  writeFileSync(join(folder, MAPS), JSON.stringify(maps))
  writeFileSync(join(folder, MANIFEST), JSON.stringify({ index, total, files: files.length }))
}

/** Reads one slice back, or undefined where the folder holds none or not all of it. */
export function readSlice(folder) {
  try {
    const slice = JSON.parse(readFileSync(join(folder, MANIFEST), 'utf8'))
    const maps = JSON.parse(readFileSync(join(folder, MAPS), 'utf8'))
    const lines = readFileSync(join(folder, FILES), 'utf8').split('\n').filter(Boolean)
    const files = lines.map((line) => {
      const { name, result, maps: named } = JSON.parse(line)
      return { name, result, maps: named.map(([url, key]) => [url, maps[key]]) }
    })
    return files.length === slice.files ? { ...slice, files } : undefined
  } catch {
    return undefined
  }
}

/** Writes files in V8's own form, for Node to read. Two runners may give one name, so a taken name moves on. */
export function writeRaw(folder, files) {
  mkdirSync(folder, { recursive: true })
  const taken = new Set()
  for (const { name, result, maps } of files) {
    let free = name
    for (let next = 1; taken.has(free); next += 1)
      free = name.replace(/-(\d+)\.json$/u, `-$1${String(next).padStart(4, '0')}.json`)
    taken.add(free)
    writeFileSync(
      join(folder, free),
      JSON.stringify({ result, 'source-map-cache': Object.fromEntries(maps) }),
    )
  }
}
