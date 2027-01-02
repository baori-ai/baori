#!/usr/bin/env node
// plugin-build.mjs builds Baori's plugin for Claude Code and Codex from plugins/baori, with one pinned Paqad inside
// it (I11, I30, AF-D123, AF-D167). The input is the paqad-ai npm tarball, checked against
// plugins/baori/paqad-pin.json: the sha512 of its bytes, its name and version and the fingerprint of its tree. The
// build also checks Baori's tool list under the MCP tool standard, the skills in plugins/baori/skills, and in each
// built host copy the visible names, the bundled skills and agents and the optional engines. Every copy is made in
// a scratch folder first, so a refused build writes nothing into --out. The helpers live in plugins/build.
//
//   node scripts/plugin-build.mjs --paqad <paqad-ai-<version>.tgz> --out <folder>
//
// A stand-in Paqad package is built only when a test passes `standIn: true` to buildPlugin. The command line has no
// such flag, so a stand-in is always refused there.
import { cpSync, mkdirSync, mkdtempSync, rmSync, statSync } from 'node:fs'
import { tmpdir } from 'node:os'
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
import { nameProblems, readAllow } from '../plugins/build/names.mjs'
import { STAGE_AGENTS } from '../plugins/build/rebrand.mjs'
import {
  checkPackage,
  documentProblems,
  engineProblems,
  toolProblems,
  treeFingerprint,
} from '../plugins/build/release.mjs'
import { bundledProblems, skillProblems } from '../plugins/build/skills.mjs'

export { PluginBuildError, skillProblems, treeFingerprint }

const HOSTS = ['claude-code', 'codex']

/** Every file of a built host copy, relative, for the bundle checks. */
export const builtFiles = (dir) => (statSync(dir).isDirectory() ? listFiles(dir) : [])

const refuseOn = (problems) => {
  if (problems.length > 0) refuse(`The plugin build is refused:\n- ${problems.join('\n- ')}`)
}

/** The problems of the input before anything is assembled: tool names, package documents and Baori's skills. */
async function inputProblems({ packageDir, options, pluginDir }) {
  const shapes = readJson(options.shapesFile ?? join(SOURCE, 'paqad-shapes.json'))
  const { TOOL_NAMES } = await standard()
  return [
    ...(await toolProblems(options.toolList ?? TOOL_NAMES)),
    ...(await documentProblems({ packageDir, shapes })),
    ...(await skillProblems({ pluginDir, toolNames: TOOL_NAMES })),
  ]
}

/** The problems of one built host copy: names outside the allow list and any optional engine it carries. */
function hostProblems(host, dir, allow) {
  const engines = engineProblems(dir).map(
    (engine) =>
      `${host}: carries ${engine}; Paqad installs it on demand, so the bundle may not ship it`,
  )
  return [...nameProblems(dir, allow).map((one) => `${host}/${one}`), ...engines]
}

/** Assembles every asked host into stage/<host> and gives every problem the built copies have. */
function assemble({ stage, packageDir, options, pluginDir, packagesDir, pin, standIn, hosts }) {
  const source = readJson(join(pluginDir, 'plugin.json'))
  const version = readJson(join(packagesDir, 'baori/package.json')).version
  const stages = options.stages ?? STAGE_AGENTS
  const allow = readAllow(options.allowFile)
  const problems = []
  for (const host of hosts) {
    const out = join(stage, host)
    copyRuntime({ out, packagesDir, packageDir })
    writeHost({ host, out, source, packageDir, version, pin, standIn, pluginDir, stages })
    problems.push(...hostProblems(host, out, allow))
  }
  return { version, problems: [...problems, ...bundledProblems({ outDir: stage })] }
}

/**
 * Builds the plugin for every host, or for the `hosts` it is given, into outDir/<host>. Refuses, naming the next step, on a package that is not the
 * pin or on any problem of the input or the built copies; a refused build leaves outDir as it was.
 */
export async function buildPlugin(options) {
  const { tarball, paqadDir, outDir, standIn = false, hosts = HOSTS } = options
  const pluginDir = options.pluginDir ?? SOURCE
  const packagesDir = options.packagesDir ?? join(ROOT, 'packages')
  const pin = readJson(options.pinFile ?? join(SOURCE, 'paqad-pin.json'))
  const work = mkdtempSync(join(tmpdir(), 'baori-plugin-build-'))
  try {
    const checked = await checkPackage({
      tarball,
      paqadDir,
      pin,
      standIn,
      workDir: join(work, 'package'),
    })
    const { packageDir } = checked
    refuseOn(await inputProblems({ packageDir, options, pluginDir }))
    const stage = join(work, 'out')
    const shared = { options, pluginDir, packagesDir, pin, standIn, hosts }
    const built = assemble({ stage, packageDir, ...shared })
    refuseOn(built.problems)
    rmSync(outDir, { recursive: true, force: true })
    mkdirSync(outDir, { recursive: true })
    for (const host of hosts) cpSync(join(stage, host), join(outDir, host), { recursive: true })
    return { hosts, version: built.version, paqad: pin }
  } finally {
    rmSync(work, { recursive: true, force: true })
  }
}

const flag = (args, name) => {
  const at = args.indexOf(name)
  return at === -1 ? undefined : args[at + 1]
}

async function cli(args) {
  const paqad = flag(args, '--paqad')
  const out = flag(args, '--out')
  if (paqad === undefined || out === undefined || !paqad.endsWith('.tgz'))
    refuse(
      'Give --paqad <the pinned paqad-ai .tgz from npm pack> and --out <the folder to build into>.',
    )
  const built = await buildPlugin({ tarball: resolve(paqad), outDir: resolve(out) })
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
