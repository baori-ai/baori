// The bundle's hooks.json: Paqad's hooks with Baori's names and session start, plus Baori's own hooks. The stage-agent
// matchers are rebuilt from the stage list by stageAgentMatchers, modelled on Paqad's builder of the same name, never
// by a blind replace. A pinned Paqad whose agents or matchers the build does not know is refused.
import { existsSync, readdirSync, readFileSync } from 'node:fs'
import { join } from 'node:path'
import { paqadCodexHooks } from './codex-builder.mjs'
import { refuse } from './common.mjs'
import { checkAgents, rebuildMatcher, STAGE_AGENTS, UPDATE } from './rebrand.mjs'

const ROOTS = { 'claude-code': '${CLAUDE_PLUGIN_ROOT}', codex: '${PLUGIN_ROOT}' }
const WINDOWS_ROOT = '%PLUGIN_ROOT%'
const SESSION_START = 'plugin-session-start.mjs'
const CODEX_HOST = 'codex-cli'

const sessionStartOf = (command, root) => {
  const old = `node "${root}/runtime/hooks/${SESSION_START}"`
  return command.startsWith(old)
    ? `node "${root}/hooks/bundle-version.mjs"${command.slice(old.length)}`
    : undefined
}

/** One of Paqad's hooks for the bundle: its command checked, its session start sent through Baori's sync. */
function bundleHook(hook, root, found) {
  const runtime = `node "${root}/runtime/hooks/`
  if (typeof hook.command !== 'string' || !hook.command.startsWith(runtime))
    refuse(
      `The pinned Paqad has the hook command ${hook.command}, which does not run from runtime/hooks. ${UPDATE}`,
    )
  const start = sessionStartOf(hook.command, root)
  if (start === undefined) return { ...hook }
  found.push(start)
  const windows =
    hook.commandWindows === undefined
      ? {}
      : { commandWindows: sessionStartOf(hook.commandWindows, WINDOWS_ROOT) }
  return { ...hook, command: start, ...windows }
}

const programPath = (program) =>
  program === 'baori' ? 'runtime/baori/bin/baori.js' : `runtime/${program}`

/** Baori's own hooks from plugins/baori/plugin.json, in the hooks.json entry shape. The plugin root is quoted. */
function ownHooks(source, { root, host, windowsRoot = WINDOWS_ROOT }) {
  return source.hooks.map((hook) => {
    const path = hook.script ?? programPath(hook.program)
    const args = hook.script === undefined ? ` ${hook.args.join(' ')}` : ''
    const command = `node "${root}/${path}"${args}`
    const windows =
      host === 'codex' ? { commandWindows: `node "${windowsRoot}/${path}"${args}` } : {}
    return { event: hook.event, hook: { type: 'command', command, ...windows } }
  })
}

const scriptOf = (command) => /\/([\w.-]+\.m?js)"?(?: |$)/u.exec(command)?.[1]

const UNSAFE = [
  ['"', 'a double quote'],
  ['$', 'a dollar sign'],
  ['`', 'a backtick'],
  ['%', 'a percent sign'],
]

/** Refuses a plugin root the hook commands cannot hold safely. The host's own placeholder is the only root with a $ or %. */
function checkRoot(root, placeholder) {
  if (root === placeholder) return
  for (const [bad, name] of UNSAFE)
    if (root.includes(bad))
      refuse(
        `The plugin root ${root} contains ${name}, which the hook commands cannot quote safely. Use a plugin root without it.`,
      )
}

function mergeHooks({ paqadHooks, source, host, stages, agents, root = ROOTS[host], windowsRoot }) {
  checkRoot(root, ROOTS[host])
  checkRoot(windowsRoot ?? WINDOWS_ROOT, WINDOWS_ROOT)
  const found = []
  const hooks = {}
  for (const [event, entries] of Object.entries(paqadHooks.hooks ?? {})) {
    hooks[event] = entries.map((entry) => ({
      ...entry,
      ...(entry.matcher === undefined
        ? {}
        : { matcher: rebuildMatcher(entry.matcher, { stages, agents }) }),
      hooks: entry.hooks.map((hook) => bundleHook(hook, ROOTS[host], found)),
    }))
  }
  if (found.length !== 1)
    refuse(
      `The pinned Paqad has ${found.length} ${SESSION_START} commands where the build expects one. ${UPDATE}`,
    )
  const paqadScripts = new Set(
    Object.values(hooks)
      .flat()
      .flatMap((one) => one.hooks)
      .map((hook) => scriptOf(hook.command)),
  )
  for (const { event, hook } of ownHooks(source, { root, host, windowsRoot })) {
    const script = scriptOf(hook.command)
    if (script !== 'baori.js' && paqadScripts.has(script))
      refuse(
        `Baori's hook ${hook.command} repeats Paqad's hook ${script}. Remove it from plugins/baori/plugin.json.`,
      )
    ;(hooks[event] ??= []).push({ hooks: [hook] })
  }
  return { hooks }
}

/** The Claude Code hooks.json: Paqad's hooks for Baori, no band module, Baori's hooks added. */
export function claudeHooks({ paqadHooks, source, stages = STAGE_AGENTS, agents, root }) {
  return mergeHooks({ paqadHooks, source, host: 'claude-code', stages, agents, root })
}

/**
 * The Codex hooks.json, from Paqad's own Codex hooks (serializeOpenAIPluginHooksJson). Given the Claude Code hooks
 * instead (a stand-in), it moves them to ${PLUGIN_ROOT} and gives the session start its codex-cli argument.
 */
export function codexHooks({
  paqadHooks,
  source,
  stages = STAGE_AGENTS,
  agents,
  root,
  windowsRoot,
}) {
  const text = JSON.stringify(paqadHooks)
  const codex = text.includes(ROOTS['claude-code'])
    ? JSON.parse(
        text
          .replaceAll(ROOTS['claude-code'], ROOTS.codex)
          .replaceAll(`${SESSION_START}\\"`, `${SESSION_START}\\" ${CODEX_HOST}`),
      )
    : paqadHooks
  return mergeHooks({ paqadHooks: codex, source, host: 'codex', stages, agents, root, windowsRoot })
}

/** Paqad's agent names in the package, from its manifest when it has one, else from the agents folder. */
export function packageAgents(packageDir) {
  const manifest = join(packageDir, '.claude-plugin/plugin.json')
  const listed = existsSync(manifest)
    ? JSON.parse(readFileSync(manifest, 'utf8')).agents
    : undefined
  if (Array.isArray(listed))
    return listed.map((path) => path.slice(path.lastIndexOf('/') + 1).replace(/\.md$/u, ''))
  const dir = join(packageDir, 'runtime/claude-plugin/agents')
  return existsSync(dir)
    ? readdirSync(dir)
        .filter((one) => one.endsWith('.md'))
        .sort()
        .map((one) => one.slice(0, -3))
    : []
}

/** Paqad's hooks for a host, read from the package. */
export function paqadHooksFor({ host, packageDir, standIn = false }) {
  const claude = JSON.parse(
    readFileSync(join(packageDir, 'runtime/claude-plugin/hooks.json'), 'utf8'),
  )
  if (host !== 'codex') return claude
  return paqadCodexHooks(packageDir, { standIn }) ?? claude
}

/** The bundle's hooks for one host, straight from the package folder. */
export function bundleHooks({
  host,
  packageDir,
  paqadDir,
  source,
  standIn = false,
  stages = STAGE_AGENTS,
}) {
  const dir = packageDir ?? paqadDir
  const agents = packageAgents(dir)
  checkAgents(agents, stages)
  const paqadHooks = paqadHooksFor({ host, packageDir: dir, standIn })
  const build = host === 'codex' ? codexHooks : claudeHooks
  return build({ paqadHooks, source, stages, agents })
}
