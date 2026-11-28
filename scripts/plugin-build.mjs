#!/usr/bin/env node
// plugin-build.mjs builds Baori's plugin for Claude Code and Codex from plugins/baori, with one pinned Paqad inside
// it (I11, I30, AF-D123, AF-D167). The pin is plugins/baori/paqad-pin.json. The build refuses any Paqad whose version
// or fingerprint is not the pin, an empty pin, a Paqad whose recorded handshake breaks the MCP tool standard or whose
// documents break the published shape, and a plugin folder whose skills break the plugin rules. The helpers live in
// plugins/build.
//
//   node scripts/plugin-build.mjs --paqad <folder of the pinned Paqad release> --out <folder>
//
// A stand-in Paqad (test/__fixtures__/paqad-stand-in) is built only when a test passes `standIn: true` to
// buildPlugin. The command line has no such flag, so a stand-in is always refused there.
import { rmSync, statSync } from 'node:fs'
import { join, resolve } from 'node:path'
import process from 'node:process'
import { pathToFileURL } from 'node:url'
import { copyRuntime, writeHost } from '../plugins/build/assemble.mjs'
import {
  listFiles,
  PluginBuildError,
  readJson,
  refuse,
  ROOT,
  SOURCE,
  standard,
} from '../plugins/build/common.mjs'
import { checkRelease, paqadProblems, treeFingerprint } from '../plugins/build/release.mjs'
import { skillProblems } from '../plugins/build/skills.mjs'

export { PluginBuildError, skillProblems, treeFingerprint }

const HOSTS = ['claude-code', 'codex']

/** Every file of a built host copy, relative, for the bundle checks. */
export const builtFiles = (dir) => (statSync(dir).isDirectory() ? listFiles(dir) : [])

/** Every problem the bundle has before anything is written: Paqad's handshake and documents, and the skills. */
async function bundleProblems({ paqadDir, release, options, pluginDir }) {
  const shapes = readJson(options.shapesFile ?? join(SOURCE, 'paqad-shapes.json'))
  const found = await paqadProblems({ paqadDir, release, shapes })
  const toolNames = [...(await standard()).TOOL_NAMES, ...found.names]
  const skills = await skillProblems({ pluginDir, toolNames })
  return [...found.tools, ...found.documents, ...skills]
}

/** Builds the plugin for every host into outDir/<host>. Refuses, naming the next step, on anything unpinned. */
export async function buildPlugin(options) {
  const { paqadDir, outDir, standIn = false } = options
  const pluginDir = options.pluginDir ?? SOURCE
  const packagesDir = options.packagesDir ?? join(ROOT, 'packages')
  const pin = readJson(options.pinFile ?? join(SOURCE, 'paqad-pin.json'))
  const release = checkRelease({ paqadDir, pin, standIn })
  const problems = await bundleProblems({ paqadDir, release, options, pluginDir })
  if (problems.length > 0) refuse(`The plugin build is refused:\n- ${problems.join('\n- ')}`)
  const source = readJson(join(pluginDir, 'plugin.json'))
  const version = readJson(join(packagesDir, 'baori/package.json')).version
  rmSync(outDir, { recursive: true, force: true })
  for (const host of HOSTS) {
    const out = join(outDir, host)
    copyRuntime({ out, packagesDir, paqadDir })
    writeHost({ host, out, source, release, version, pin, standIn })
  }
  return { hosts: HOSTS, version, paqad: pin }
}

const flag = (args, name) => {
  const at = args.indexOf(name)
  return at === -1 ? undefined : args[at + 1]
}

async function cli(args) {
  const paqad = flag(args, '--paqad')
  const out = flag(args, '--out')
  if (paqad === undefined || out === undefined)
    refuse('Give --paqad <the pinned Paqad release folder> and --out <the folder to build into>.')
  const built = await buildPlugin({ paqadDir: resolve(paqad), outDir: resolve(out) })
  process.stdout.write(
    `Built Baori ${built.version} for ${built.hosts.join(' and ')} with Paqad ${built.paqad.version}.\n`,
  )
}

if (process.argv[1] !== undefined && import.meta.url === pathToFileURL(process.argv[1]).href) {
  cli(process.argv.slice(2)).catch((error) => {
    process.stderr.write(`${error instanceof PluginBuildError ? error.message : error.stack}\n`)
    process.exit(1)
  })
}
