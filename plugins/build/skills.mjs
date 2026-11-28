// The plugin rules for skill and agent files (AC-96 to AC-98): one guide skill at most, made through Paqad's
// authoring flow, naming only tools that exist.
import { createHash } from 'node:crypto'
import { existsSync, readdirSync, readFileSync } from 'node:fs'
import { join } from 'node:path'
import { readJson, standard } from './common.mjs'

const BANNED = /pin|keep-awake|i29|north-star/u

const skillDirs = (dir) =>
  existsSync(dir)
    ? readdirSync(dir, { withFileTypes: true }).filter((one) => one.isDirectory())
    : []

/** An authoring record is `authoring.json` beside SKILL.md: lane full and the sha256 of the file it vouches for. */
function recordProblems(dir, name, text) {
  const file = join(dir, 'authoring.json')
  const record = existsSync(file) ? readJson(file) : {}
  const hash = `sha256:${createHash('sha256').update(text).digest('hex')}`
  return record.lane === 'full' && record.content_hash === hash
    ? []
    : [`skills/${name}: no authoring record from the full lane matches this file`]
}

function toolProblems({ text, name, toolNames, actions }) {
  const named = [...text.matchAll(/`([a-z]+(?:_[a-z]+)+)`/gu)].map((one) => one[1])
  return named
    .filter((tool) => actions.includes(tool.slice(tool.lastIndexOf('_') + 1)))
    .filter((tool) => !toolNames.includes(tool))
    .map((tool) => `skills/${name}: ${tool} is not in tools/list`)
}

function oneSkillProblems(dir, name, context) {
  const file = join(dir, 'SKILL.md')
  if (!existsSync(file)) return [`skills/${name}: SKILL.md is missing`]
  const text = readFileSync(file, 'utf8')
  return [...recordProblems(dir, name, text), ...toolProblems({ ...context, text, name })]
}

/** The problems of the plugin's skill and agent files: authoring record, known tool names and the count rules. */
export async function skillProblems({ pluginDir, toolNames }) {
  const actions = Object.keys((await standard()).RULES.actions)
  const folders = skillDirs(join(pluginDir, 'skills'))
  const problems = folders.length > 1 ? ['skills: more than the one guide skill'] : []
  for (const folder of folders) {
    if (BANNED.test(folder.name))
      problems.push(`skills/${folder.name}: pin filling, keep-awake and I29 have no skill`)
    const dir = join(pluginDir, 'skills', folder.name)
    problems.push(...oneSkillProblems(dir, folder.name, { toolNames, actions }))
  }
  if (existsSync(join(pluginDir, 'agents')))
    problems.push('agents: the plugin has no agents folder')
  return problems
}
