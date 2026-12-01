// The visible-name scan of a built host copy: every manifest, hooks file, agent, skill and marketplace file says
// Baori. "paqad" may stay only where plugins/baori/name-scan-allow.json says why.
import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { listFiles, readJson, SOURCE } from './common.mjs'

const NAME = /paqad/giu

/** The committed allow list: path patterns not scanned and name patterns that may stay, each with its reason. */
export const readAllow = (file = join(SOURCE, 'name-scan-allow.json')) => readJson(file)

const compile = (entries) => entries.map((entry) => new RegExp(entry.pattern, 'gu'))

/** The spans of a text the allowed names cover. */
function allowedSpans(text, names) {
  return names.flatMap((pattern) =>
    [...text.matchAll(pattern)].map((match) => [match.index, match.index + match[0].length]),
  )
}

const tokenAt = (text, at) => {
  const start = text.slice(0, at).search(/\S+$/u)
  const end = text.slice(at).search(/\s/u)
  return text.slice(start === -1 ? at : start, end === -1 ? undefined : at + end)
}

function textProblems(file, text, names) {
  const spans = allowedSpans(text, names)
  return [...text.matchAll(NAME)]
    .filter((match) => !spans.some(([from, to]) => match.index >= from && match.index < to))
    .map((match) => {
      const line = text.slice(0, match.index).split('\n').length
      return `${file}:${line}: ${tokenAt(text, match.index)} names Paqad outside the allow list. Rebrand it, or add it to plugins/baori/name-scan-allow.json with the reason it stays.`
    })
}

/** Every visible Paqad name in a built host copy that the allow list does not cover. */
export function nameProblems(dir, allow = readAllow()) {
  const paths = compile(allow.paths)
  const names = compile(allow.names)
  const problems = []
  for (const file of listFiles(dir)) {
    if (paths.some((pattern) => new RegExp(pattern.source, 'u').test(file))) continue
    problems.push(...textProblems(file, file, names))
    problems.push(...textProblems(file, readFileSync(join(dir, file), 'utf8'), names))
  }
  return [...new Set(problems)]
}

/** The scan with the committed allow list. */
export const visibleNameProblems = (hostDir) => nameProblems(hostDir)
