/**
 * The committed host settings baori create writes (I6, AF-D46, AF-D97, AF-D123): the host sandbox always on and
 * failing closed, no unsandboxed escape, writes to the set-aside marker denied, the network held to an allow list,
 * keys hidden and git push refused. Claude Code also gets the one declared plugin, baori@eliyce. Spike S1
 * (docs/design/spike-s1-sandbox.md) checks these keys against the hosts.
 */

/** The marker baori leave commits; the AI may never write it (I31, AF-D145). */
export const SET_ASIDE_PATTERN = '**/.baori/set-aside'

/** Saved cases, real and scrubbed alike: the AI never reads, edits or writes them; the case_* tools are its only way in (A-09). */
export const CASES_PATTERN = '**/.baori/cases/**'

/** The permission rules that keep the AI out of saved cases. */
export const CASES_DENY: readonly string[] = ['Read', 'Edit', 'Write'].map(
  (tool) => `${tool}(${CASES_PATTERN})`,
)

/** The folder the host sandbox may not read. */
export const CASES_SANDBOX_DENY = '**/.baori/cases/'

/**
 * The hosts a sandboxed command may reach: the package registry only. Claude Code reaches its own model API outside
 * the command sandbox, so no sandboxed command needs a model host.
 */
export const ALLOWED_HOSTS = ['registry.npmjs.org'] as const

/** Where each host reads its committed project settings, relative to the repository root. */
export const HOST_FILES = {
  'claude-code': '.claude/settings.json',
  codex: '.codex/config.toml',
} as const

/** The hosts Baori writes sandbox settings for. */
export type SandboxHost = keyof typeof HOST_FILES

const hiddenReads = ['~/.ssh/**', '~/.aws/**', '~/.config/gcloud/**', '~/.azure/**', '**/.env']

const claudeSettings = {
  sandbox: {
    enabled: true,
    failIfUnavailable: true,
    allowUnsandboxedCommands: false,
    network: { allowedDomains: [...ALLOWED_HOSTS] },
    filesystem: { denyWrite: [SET_ASIDE_PATTERN], denyRead: [CASES_SANDBOX_DENY] },
  },
  permissions: {
    deny: [
      `Edit(${SET_ASIDE_PATTERN})`,
      `Write(${SET_ASIDE_PATTERN})`,
      ...CASES_DENY,
      'Bash(git push:*)',
      ...hiddenReads.map((path) => `Read(${path})`),
    ],
  },
  extraKnownMarketplaces: {
    eliyce: { source: { source: 'github', repo: 'Eliyce/paqad-claude-plugin' } },
  },
  enabledPlugins: { 'baori@eliyce': true },
}

/**
 * Codex fails closed: approval "never" means the model can never ask to run a command outside the sandbox, so a
 * command the sandbox refuses just fails. Codex has no per-path write deny key, so the set-aside marker rests on
 * the workspace sandbox and on the gate (spike-s1-sandbox.md).
 */
const codexConfig = [
  '# Baori keeps Codex sandboxed in this project (I6). Spike S1 checks these keys.',
  'sandbox_mode = "workspace-write"',
  'approval_policy = "never"',
  '',
  '[sandbox_workspace_write]',
  'network_access = false',
  '',
].join('\n')

/** The bytes of each host's settings file. */
export function hostSettingsText(host: SandboxHost): string {
  return host === 'claude-code' ? `${JSON.stringify(claudeSettings, null, 2)}\n` : codexConfig
}

const isObject = (value: unknown): value is Record<string, unknown> =>
  typeof value === 'object' && value !== null && !Array.isArray(value)

/** The object under a key, or an empty one. */
const objectAt = (
  parent: Record<string, unknown> | undefined,
  key: string,
): Record<string, unknown> => {
  const value = parent?.[key]
  return isObject(value) ? value : {}
}

/** A list with the wanted entries added when they are missing, and whether any was. */
function withEntries(
  list: unknown,
  wanted: readonly string[],
): { list: unknown[]; added: boolean } {
  const have = Array.isArray(list) ? (list as unknown[]) : []
  const missing = wanted.filter((entry) => !have.includes(entry))
  return { list: [...have, ...missing], added: missing.length > 0 }
}

/**
 * The Claude Code settings with the saved-case deny merged in, every other entry kept (AC-111). Gives the same
 * text when nothing was missing, and undefined when the text is not a JSON object. A file with no sandbox table
 * gets the permission rules only: the table is not made here.
 */
export function withCasesDeny(text: string): string | undefined {
  let settings: unknown
  try {
    settings = JSON.parse(text)
  } catch {
    return undefined
  }
  if (!isObject(settings)) return undefined
  const permissions = objectAt(settings, 'permissions')
  const sandbox = objectAt(settings, 'sandbox')
  const hasSandbox = isObject(settings.sandbox)
  const filesystem = objectAt(sandbox, 'filesystem')
  const deny = withEntries(permissions.deny, CASES_DENY)
  const denyRead = withEntries(filesystem.denyRead, hasSandbox ? [CASES_SANDBOX_DENY] : [])
  if (!deny.added && !denyRead.added) return text
  const merged = { ...settings, permissions: { ...permissions, deny: deny.list } }
  const table = { ...sandbox, filesystem: { ...filesystem, denyRead: denyRead.list } }
  return `${JSON.stringify(hasSandbox ? { ...merged, sandbox: table } : merged, null, 2)}\n`
}
