import { isDeepStrictEqual } from 'node:util'

import { PublishRefusal, refuseOlder, remoteOf } from './git.mjs'

/** The marketplace files, and where the entry of each host points: the tag of the release in that host's repository. */
const SOURCES = {
  '.claude-plugin/marketplace.json': (repositories, ref) => ({
    source: 'github',
    repo: repositories['claude-code'],
    ref,
  }),
  '.agents/plugins/marketplace.json': (repositories, ref) => ({
    source: 'url',
    url: remoteOf(repositories.codex),
    ref,
  }),
}

/** The end of the JSON value that starts at a place: brackets are counted, and those inside a string are not. */
function endOf(text, start) {
  let depth = 0
  for (const { 0: mark, index } of text.slice(start).matchAll(/"(?:\\.|[^"\\])*"|[{}[\]]/gu)) {
    if (mark === '{' || mark === '[') depth += 1
    else if (mark === '}' || mark === ']') depth -= 1
    if (depth === 0) return start + index + mark.length
  }
  throw new PublishRefusal('The marketplace file is not JSON.')
}

/** Where the entries of the plugins list stand in the text. The list is the value of a key of the outermost object. */
function entryPlaces(text, count) {
  const list = [...text.matchAll(/"plugins"\s*:\s*\[/gu)].find(
    ({ index }) => depthAt(text, index) === 1,
  )
  let at = list.index + list[0].length
  return Array.from({ length: count }, () => {
    const start = text.indexOf('{', at)
    at = endOf(text, start)
    return { start, end: at }
  })
}

function depthAt(text, place) {
  let depth = 0
  for (const { 0: mark } of text.slice(0, place).matchAll(/"(?:\\.|[^"\\])*"|[{}[\]]/gu)) {
    if (mark === '{' || mark === '[') depth += 1
    else if (mark === '}' || mark === ']') depth -= 1
  }
  return depth
}

function pluginsOf(text, file) {
  try {
    const { plugins } = JSON.parse(text)
    if (Array.isArray(plugins)) return plugins
  } catch {
    throw new PublishRefusal(`${file} is not JSON. Repair it by hand, then run the job again.`)
  }
  throw new PublishRefusal(
    `${file} has no plugins list. Repair it by hand, then run the job again.`,
  )
}

const laidOut = (entry, text, start) => {
  const indent = /[ \t]*$/u.exec(text.slice(0, start))?.[0] ?? ''
  return JSON.stringify(entry, null, 2).split('\n').join(`\n${indent}`)
}

/**
 * The marketplace text with Baori's own entry at a release. Every other byte stays: the other entries belong to other
 * products. A person adds the entry once, so a release never puts a plugin on the shelf by itself.
 */
function withEntry(text, { file, name, source, version }) {
  const plugins = pluginsOf(text, file)
  const own = plugins.flatMap((one, at) => (one?.name === name ? [at] : []))
  if (own.length !== 1)
    throw new PublishRefusal(
      `${file} has ${String(own.length)} entries named ${name}. Keep one there by hand; a release only updates it.`,
    )
  const [at] = own
  refuseOlder(plugins[at].version, version, `The entry ${name} of ${file}`)
  const entry = { ...plugins[at], source, version }
  if (isDeepStrictEqual(entry, plugins[at])) return text
  const { start, end } = entryPlaces(text, plugins.length)[at]
  const next = text.slice(0, start) + laidOut(entry, text, start) + text.slice(end)
  if (!isDeepStrictEqual(pluginsOf(next, file), plugins.with(at, entry)))
    throw new PublishRefusal(`${file} would change in more than the entry ${name}.`)
  return next
}

/** The new text of both marketplace files, for pushFiles. */
export const marketplaceEdit =
  ({ name, version, repositories }) =>
  (read) =>
    Object.fromEntries(
      Object.entries(SOURCES).map(([file, sourceOf]) => {
        const text = read(file)
        if (text === undefined)
          throw new PublishRefusal(`The marketplace has no ${file}. Add it by hand with one entry.`)
        const source = sourceOf(repositories, `v${version}`)
        return [file, withEntry(text, { file, name, source, version })]
      }),
    )
