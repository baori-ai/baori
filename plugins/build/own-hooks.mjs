// Baori's own hooks as the bundle's hooks.json holds them: the command from the plugin root, and the tools it runs for.
import { refuse } from './common.mjs'

export const WINDOWS_ROOT = '%PLUGIN_ROOT%'

const programPath = (program) =>
  program === 'baori' ? 'runtime/baori/bin/baori.js' : `runtime/${program}`

/** The tools a hook of Baori runs for on this host. One that names tools on some hosts only is refused, never built for all. */
function matcherOf(hook, host) {
  const matcher = hook.matcher[host]
  if (typeof matcher !== 'string' || matcher === '')
    refuse(
      `Baori's ${hook.event} hook names no tools for ${host}. Add them to its matcher in plugins/baori/plugin.json.`,
    )
  return matcher
}

/** Baori's own hooks from plugins/baori/plugin.json, in the hooks.json entry shape. The plugin root is quoted. */
export function ownHooks(source, { root, host, windowsRoot = WINDOWS_ROOT }) {
  return source.hooks.map((hook) => {
    const path = hook.script ?? programPath(hook.program)
    const args = hook.script === undefined ? ` ${hook.args.join(' ').replace('{host}', host)}` : ''
    const command = `node "${root}/${path}"${args}`
    const windows =
      host === 'codex' ? { commandWindows: `node "${windowsRoot}/${path}"${args}` } : {}
    const matcher = hook.matcher === undefined ? {} : { matcher: matcherOf(hook, host) }
    return { event: hook.event, matcher, hook: { type: 'command', command, ...windows } }
  })
}
