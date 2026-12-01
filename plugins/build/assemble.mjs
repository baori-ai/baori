// Writes one host's copy of the plugin: Paqad's package at the plugin root, Baori's runtime beside it, and Baori's
// manifest, MCP server, hooks, agents and skills on top (I11, I30, AF-D123, AF-D167).
import { cpSync, existsSync, mkdirSync, readdirSync, readFileSync, writeFileSync } from 'node:fs'
import { dirname, join } from 'node:path'
import { bundleHooks, packageAgents } from './hooks.mjs'
import { readJson, refuse, SOURCE } from './common.mjs'
import {
  agentFileName,
  BRAND,
  rebrandAgent,
  rebrandBin,
  rebrandSkill,
  STAGE_AGENTS,
} from './rebrand.mjs'

const ROOTS = { 'claude-code': '${CLAUDE_PLUGIN_ROOT}', codex: '${PLUGIN_ROOT}' }
// What the plugin root needs from Paqad's npm package. Its own manifest and README would show Paqad's name.
const PAQAD_PARTS = ['package.json', 'dist', 'runtime', 'LICENSE']
const PAQAD_AGENTS = 'runtime/claude-plugin/agents'
const PAQAD_SKILLS = 'runtime/claude-plugin/skills'
const PAQAD_BIN = 'runtime/claude-plugin/bin'

/** One MCP server per product, no prefix on tool names: only Baori's, since Paqad ships no MCP server. */
export function serversOf(source, host = 'claude-code') {
  return Object.fromEntries(
    source.servers.map((one) => [
      one.name,
      { command: 'node', args: [`${ROOTS[host]}/${one.entry}`] },
    ]),
  )
}

// Paqad's band module (with its /paqad and /paqad-hud commands) and build leftovers stay out (AC-23).
const shipped = (path) =>
  !/[/\\]runtime[/\\]claude-plugin[/\\]mod(?:[/\\]|$)/u.test(path) &&
  !/\.(?:map|d\.ts)$/u.test(path)

/** Copies Paqad's package to the plugin root and Baori's baori and mcp packages to runtime/baori and runtime/mcp. */
export function copyRuntime({ out, packagesDir, packageDir, paqadDir }) {
  const from = packageDir ?? paqadDir
  for (const part of PAQAD_PARTS)
    if (existsSync(join(from, part)))
      cpSync(join(from, part), join(out, part), { recursive: true, filter: shipped })
  for (const name of ['baori', 'mcp']) {
    const dir = join(packagesDir, name)
    if (!existsSync(join(dir, 'dist')))
      refuse(`${dir} has no dist folder. Run npm run build first.`)
    if (existsSync(join(out, 'runtime', name)))
      refuse(
        `Paqad's package already has runtime/${name}, where Baori's ${name} package goes. Update plugins/build/assemble.mjs for it.`,
      )
    for (const part of ['bin', 'dist', 'package.json'])
      cpSync(join(dir, part), join(out, 'runtime', name, part), { recursive: true })
  }
}

const write = (file, value) => {
  mkdirSync(dirname(file), { recursive: true })
  writeFileSync(file, typeof value === 'string' ? value : `${JSON.stringify(value, null, 2)}\n`)
}

/** Paqad's agents as baori-*.md, rebranded. Returns their manifest paths. */
function writeAgents(out, packageDir, agents) {
  return agents.map((name) => {
    const file = agentFileName(`${name}.md`)
    write(
      join(out, 'agents', file),
      rebrandAgent(readFileSync(join(packageDir, PAQAD_AGENTS, `${name}.md`), 'utf8')),
    )
    return `./agents/${file}`
  })
}

const folders = (dir) =>
  existsSync(dir)
    ? readdirSync(dir, { withFileTypes: true }).filter((one) => one.isDirectory())
    : []

/** Paqad's skills rebranded for the host, then Baori's own guide skill as written. */
function writeSkills({ host, out, packageDir, pluginDir }) {
  for (const folder of folders(join(packageDir, PAQAD_SKILLS))) {
    const from = join(packageDir, PAQAD_SKILLS, folder.name)
    for (const file of readdirSync(from)) {
      const text = readFileSync(join(from, file), 'utf8')
      write(
        join(out, 'skills', folder.name, file),
        file.endsWith('.md') ? rebrandSkill(text, host) : text,
      )
    }
  }
  for (const folder of folders(join(pluginDir, 'skills'))) {
    if (existsSync(join(out, 'skills', folder.name)))
      refuse(
        `Baori's skill ${folder.name} has the name of a bundled Paqad skill. Rename it in plugins/baori/skills.`,
      )
    cpSync(join(pluginDir, 'skills', folder.name), join(out, 'skills', folder.name), {
      recursive: true,
    })
  }
}

/** Baori's hook scripts (erase sweep and the session-start sync) beside hooks.json. */
function copyHookScripts(out, source, pluginDir) {
  const scripts = [source.session_start, ...source.hooks.map((hook) => hook.script)].filter(Boolean)
  for (const script of scripts) {
    if (!existsSync(join(pluginDir, script)))
      refuse(`plugins/baori/${script} is missing. Add it before building the plugin.`)
    cpSync(join(pluginDir, script), join(out, script))
  }
}

/** The bin's data folder fallback says baori-eliyce. */
function rebrandBins(out) {
  const dir = join(out, PAQAD_BIN)
  for (const file of existsSync(dir) ? readdirSync(dir) : [])
    writeFileSync(join(dir, file), rebrandBin(readFileSync(join(dir, file), 'utf8')))
}

/** Refuses a build whose Paqad versions disagree: the root package.json, the pin and the manifest (AC-12). */
function checkVersions(out, pin, manifest) {
  const root = readJson(join(out, 'package.json')).version
  const recorded = manifest.bundled.paqad.version
  if (root !== pin.version || recorded !== pin.version)
    refuse(
      `The bundled Paqad is ${root}, the pin says ${pin.version} and the manifest records ${recorded}. Build from the pinned package, or update plugins/baori/paqad-pin.json.`,
    )
}

/** Writes the host's manifest, marketplace file, MCP servers, hooks, agents and skills. Codex has no agents folder. */
export function writeHost(options) {
  const { host, out, source, version, pin, standIn = false, stages = STAGE_AGENTS } = options
  const packageDir = options.packageDir ?? options.paqadDir
  const pluginDir = options.pluginDir ?? SOURCE
  const hooks = bundleHooks({ host, packageDir, source, standIn, stages })
  const identity = {
    name: source.name,
    displayName: source.displayName ?? BRAND.displayName,
    version,
    description: source.description,
    homepage: source.homepage,
  }
  const bundled = {
    paqad: { version: pin.version, integrity: pin.integrity, fingerprint: pin.fingerprint },
    stand_in: standIn,
  }
  const shared = { hooks: './hooks/hooks.json', skills: './skills' }
  write(join(out, 'hooks/hooks.json'), hooks)
  copyHookScripts(out, source, pluginDir)
  writeSkills({ host, out, packageDir, pluginDir })
  rebrandBins(out)
  if (host === 'codex') {
    const manifest = { ...identity, mcpServers: serversOf(source, host), ...shared, bundled }
    checkVersions(out, pin, manifest)
    return write(join(out, '.codex-plugin/plugin.json'), manifest)
  }
  const agents = writeAgents(out, packageDir, packageAgents(packageDir))
  const manifest = { ...identity, ...shared, agents, bundled }
  checkVersions(out, pin, manifest)
  write(join(out, '.claude-plugin/plugin.json'), manifest)
  write(join(out, '.claude-plugin/marketplace.json'), marketplaceOf(source, version))
  write(join(out, '.mcp.json'), { mcpServers: serversOf(source, host) })
  return undefined
}

/** The marketplace entry: key eliyce, one plugin baori. */
export const marketplaceOf = (source, version) => ({
  name: source.marketplace.key,
  owner: { name: 'Eliyce' },
  plugins: [{ name: source.name, source: './', description: source.description, version }],
})
