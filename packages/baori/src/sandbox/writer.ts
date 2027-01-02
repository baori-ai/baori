import { spawnSync } from 'node:child_process'
import { mkdirSync, readFileSync, statSync, writeFileSync } from 'node:fs'
import { dirname, join } from 'node:path'

import type { SandboxSettingsWriter, SeamError } from '../seams/ai-first.js'
import { HOST_FILES, hostSettingsText, type SandboxHost } from './host-settings.js'

/** How the checker tries the host sandbox tool. A test gives its own. */
export interface SandboxProbe {
  readonly platform: NodeJS.Platform
  /** Runs a command and gives its exit status, or the error when it could not start. */
  readonly run: (
    command: string,
    args: readonly string[],
  ) => { status: number | null; error?: Error }
}

/** A sandbox refusal: the stable code, the next step, and a message saying both. */
export class SandboxRefusal extends Error implements SeamError {
  override readonly name = 'SandboxRefusal'
  readonly code: 'sandbox_unavailable' | 'sandbox_settings_unwritable'
  readonly next_step: string

  constructor(code: SandboxRefusal['code'], what: string, nextStep: string) {
    super(`${what} ${nextStep}`)
    this.code = code
    this.next_step = nextStep
  }
}

const hostProbe: SandboxProbe = {
  platform: process.platform,
  run: (command, args) => spawnSync(command, [...args], { stdio: 'ignore' }),
}

/** The tool each platform's host sandbox runs on, and a harmless command that proves it starts. */
const tools: Partial<Record<NodeJS.Platform, readonly [string, readonly string[]][]>> = {
  darwin: [['sandbox-exec', ['-p', '(version 1)(allow default)', '/usr/bin/true']]],
  linux: [
    ['bwrap', ['--ro-bind', '/', '/', 'true']],
    ['socat', ['-V']],
  ],
}

/** How to get the settings of a folder back, by the real path of the file. */
const restoreStep = (root: string): string => {
  const file = join(root, HOST_FILES['claude-code'])
  const path = /^[\w./-]+$/u.test(file) ? file : JSON.stringify(file)
  return `Restore the committed settings with git checkout -- ${path}, then start the session again.`
}

function unwritable(file: string, exists: boolean): SandboxRefusal {
  return new SandboxRefusal(
    'sandbox_settings_unwritable',
    `The sandbox settings file ${file} ${exists ? 'already exists' : 'could not be written'}, so the sandbox cannot be set up and nothing was run.`,
    'Move that file aside or make the folder writable, then run the command again.',
  )
}

function writeHost(root: string, host: SandboxHost): string {
  const file = HOST_FILES[host]
  try {
    mkdirSync(dirname(join(root, file)), { recursive: true })
    writeFileSync(join(root, file), hostSettingsText(host), { flag: 'wx' })
  } catch {
    throw unwritable(file, statSync(join(root, file), { throwIfNoEntry: false })?.isFile() === true)
  }
  return file
}

/** Whether the committed Claude Code settings still turn the sandbox on and fail closed. */
function settingsHold(root: string): boolean {
  try {
    const settings = JSON.parse(readFileSync(join(root, HOST_FILES['claude-code']), 'utf8')) as {
      sandbox?: {
        enabled?: unknown
        failIfUnavailable?: unknown
        allowUnsandboxedCommands?: unknown
      }
    }
    const sandbox = settings.sandbox
    return (
      sandbox?.enabled === true &&
      sandbox.failIfUnavailable === true &&
      sandbox.allowUnsandboxedCommands === false
    )
  } catch {
    return false
  }
}

function toolProblem(probe: SandboxProbe): SeamError | undefined {
  const needed = tools[probe.platform]
  if (needed === undefined)
    return {
      code: 'sandbox_unavailable',
      next_step: `This computer (${probe.platform}) has no host sandbox Baori can use. Open the project in WSL 2, macOS or Linux and start again.`,
    }
  for (const [command, args] of needed) {
    const ran = probe.run(command, args)
    if (ran.status === 0) continue
    const missing = (ran.error as NodeJS.ErrnoException | undefined)?.code === 'ENOENT'
    return {
      code: 'sandbox_unavailable',
      next_step: missing
        ? `The sandbox tool ${command} is not installed. Install it, then start the session again.`
        : `The sandbox tool ${command} was refused permission to start. Allow it in your system settings, then start the session again.`,
    }
  }
  return undefined
}

/** The real writer: it writes each host's committed settings once and checks the host sandbox can start. */
export function sandboxSettingsWriter(probe: SandboxProbe = hostProbe): SandboxSettingsWriter {
  return {
    write: (root, hosts) =>
      Promise.resolve().then(() => ({ written: hosts.map((host) => writeHost(root, host)) })),
    check: (root) => {
      if (!settingsHold(root))
        return Promise.resolve({
          ok: false,
          code: 'sandbox_settings_unwritable',
          next_step: `The sandbox settings are missing or no longer turn the sandbox on. ${restoreStep(root)}`,
        })
      const problem = toolProblem(probe)
      return Promise.resolve(problem === undefined ? { ok: true } : { ok: false, ...problem })
    },
  }
}
