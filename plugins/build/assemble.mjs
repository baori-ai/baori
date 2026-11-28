// Writes one host's copy of the plugin: manifest, MCP servers, hooks and the runtime the plugin starts from.
import { cpSync, existsSync, mkdirSync, writeFileSync } from 'node:fs'
import { dirname, join } from 'node:path'
import { refuse, SOURCE } from './common.mjs'

const ROOT_VAR = '${CLAUDE_PLUGIN_ROOT}'

const commandOf = (program, args) =>
  `node ${ROOT_VAR}/runtime/${program === 'baori' ? 'baori/bin/baori.js' : program} ${args.join(' ')}`.trim()

/** The hooks of the bundle: Baori's, then the bundled Paqad's own. */
export function hooksOf(source, release) {
  const own = source.hooks.map((hook) => ({
    event: hook.event,
    command:
      hook.script === undefined
        ? commandOf(hook.program, hook.args)
        : `node ${ROOT_VAR}/${hook.script}`,
  }))
  const paqad = release.hooks.map((hook) => ({
    event: hook.event,
    command: `node ${ROOT_VAR}/runtime/paqad/${hook.args.join(' ')}`,
  }))
  const byEvent = {}
  for (const { event, command } of [...own, ...paqad])
    (byEvent[event] ??= [{ hooks: [] }])[0].hooks.push({ type: 'command', command })
  return { hooks: byEvent }
}

/** One MCP server per product, no prefix on tool names: Baori's and the bundled Paqad's (AF-D167). */
export function serversOf(source, release) {
  const entries = source.servers.map((one) => [
    one.name,
    { command: 'node', args: [`${ROOT_VAR}/${one.entry}`] },
  ])
  const paqad = {
    command: release.mcp.command,
    args: release.mcp.args.map((arg) => `${ROOT_VAR}/runtime/paqad/${arg}`),
  }
  return Object.fromEntries([...entries, ['checks', paqad]])
}

/** Copies bin, dist and package.json of the baori and mcp packages and the whole Paqad release into the runtime. */
export function copyRuntime({ out, packagesDir, paqadDir }) {
  for (const name of ['baori', 'mcp']) {
    const from = join(packagesDir, name)
    if (!existsSync(join(from, 'dist')))
      refuse(`${from} has no dist folder. Run npm run build first.`)
    for (const part of ['bin', 'dist', 'package.json'])
      cpSync(join(from, part), join(out, 'runtime', name, part), { recursive: true })
  }
  cpSync(paqadDir, join(out, 'runtime/paqad'), { recursive: true })
}

const write = (file, value) => {
  mkdirSync(dirname(file), { recursive: true })
  writeFileSync(file, `${JSON.stringify(value, null, 2)}\n`)
}

/** Writes the host's manifest. Claude Code also gets the MCP file and the hooks; Codex is MCP first (AF-D66). */
export function writeHost({ host, out, source, release, version, pin, standIn }) {
  const servers = serversOf(source, release)
  const manifest = {
    name: source.name,
    version,
    description: source.description,
    homepage: source.homepage,
    bundled: { paqad: { version: pin.version, fingerprint: pin.fingerprint }, stand_in: standIn },
  }
  if (host !== 'claude-code')
    return write(join(out, '.codex-plugin/plugin.json'), { ...manifest, mcpServers: servers })
  write(join(out, '.claude-plugin/plugin.json'), manifest)
  write(join(out, '.mcp.json'), { mcpServers: servers })
  write(join(out, 'hooks/hooks.json'), hooksOf(source, release))
  cpSync(join(SOURCE, 'hooks/erase-sweep.mjs'), join(out, 'hooks/erase-sweep.mjs'))
  return undefined
}
