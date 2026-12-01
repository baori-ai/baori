// The plugin rules for skill and agent files (AC-96 to AC-98): one guide skill at most in plugins/baori/skills, made
// through Paqad's authoring flow, naming only tools that exist. A separate rule checks the bundled Paqad skills and
// agents in a built host copy (AC-25).
import { createHash } from 'node:crypto'
import { existsSync, readdirSync, readFileSync } from 'node:fs'
import { join, relative } from 'node:path'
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

const nameLine = (text) => /^name:\s*(\S+)\s*$/mu.exec(text)?.[1]

function agentProblems(hostDir) {
  const dir = join(hostDir, 'agents')
  const files = existsSync(dir) ? readdirSync(dir) : []
  const manifest = join(hostDir, '.claude-plugin/plugin.json')
  const listed = existsSync(manifest) ? (readJson(manifest).agents ?? []) : []
  const problems = files.flatMap((file) => {
    const text = readFileSync(join(dir, file), 'utf8')
    const found = []
    if (!/^baori-[a-z-]+\.md$/u.test(file))
      found.push(`agents/${file}: a bundled agent is named baori-*.md`)
    if (nameLine(text) !== file.replace(/\.md$/u, ''))
      found.push(`agents/${file}: its name: line is not the file name`)
    if (/paqad:/u.test(text)) found.push(`agents/${file}: still says paqad:`)
    if (!listed.includes(`./agents/${file}`))
      found.push(`agents/${file}: not listed in plugin.json agents`)
    return found
  })
  return [
    ...problems,
    ...listed
      .filter((path) => !files.includes(path.replace('./agents/', '')))
      .map((path) => `plugin.json lists ${path}, which is not in agents/`),
  ]
}

function bundledSkillProblems(hostDir, codex) {
  return skillDirs(join(hostDir, 'skills')).flatMap((folder) => {
    const file = join(hostDir, 'skills', folder.name, 'SKILL.md')
    if (!existsSync(file)) return [`skills/${folder.name}: SKILL.md is missing`]
    const text = readFileSync(file, 'utf8')
    const found = []
    if (nameLine(text) !== folder.name)
      found.push(`skills/${folder.name}: its name: line is not the folder name`)
    if (/paqad:/u.test(text)) found.push(`skills/${folder.name}: still says paqad:`)
    if (codex && text.includes('Claude Code:'))
      found.push(`skills/${folder.name}: the Codex copy says Claude Code:`)
    return found
  })
}

const hostDirs = (outDir) =>
  ['.claude-plugin', '.codex-plugin'].some((one) => existsSync(join(outDir, one)))
    ? [outDir]
    : skillDirs(outDir).map((one) => join(outDir, one.name))

/** The bundled Paqad skills and agents of a built plugin (one host copy or the folder of both): Baori's names only. */
export function bundledProblems({ outDir }) {
  return hostDirs(outDir).flatMap((hostDir) => {
    const codex = existsSync(join(hostDir, '.codex-plugin'))
    const agents = codex
      ? existsSync(join(hostDir, 'agents'))
        ? ['agents: the Codex copy has no agents folder']
        : []
      : agentProblems(hostDir)
    return [...agents, ...bundledSkillProblems(hostDir, codex)].map((one) =>
      hostDirs(outDir).length > 1 ? `${relative(outDir, hostDir)}/${one}` : one,
    )
  })
}
