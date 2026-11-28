/**
 * The committed host settings baori create writes (I6, AF-D46, AF-D97, AF-D123): the host sandbox always on and
 * failing closed, no unsandboxed escape, writes to the set-aside marker denied, the network held to an allow list,
 * keys hidden and git push refused. Claude Code also gets the one declared plugin, baori@eliyce. Spike S1
 * (docs/design/spike-s1-sandbox.md) checks these keys against the hosts.
 */

/** The marker baori leave commits; the AI may never write it (I31, AF-D145). */
export const SET_ASIDE_PATTERN = '**/.baori/set-aside'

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
    filesystem: { denyWrite: [SET_ASIDE_PATTERN] },
  },
  permissions: {
    deny: [
      `Edit(${SET_ASIDE_PATTERN})`,
      `Write(${SET_ASIDE_PATTERN})`,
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
