/** The real Paqad 1.135.0 runtime/claude-plugin/hooks.json, cut to the hooks with matchers that name agents. */
export const REAL_STAGES =
  '^(paqad:)?paqad-(planning|specification|development|review|checks|documentation-sync|onboarding-(docs|modules|rules|analyze|scripts))$'
export const realHooks = {
  hooks: {
    SessionStart: [
      {
        hooks: [
          {
            type: 'command',
            command: 'node "${CLAUDE_PLUGIN_ROOT}/runtime/hooks/plugin-session-start.mjs"',
          },
        ],
      },
    ],
    SubagentStart: [
      {
        matcher: REAL_STAGES,
        hooks: [
          {
            type: 'command',
            command: 'node "${CLAUDE_PLUGIN_ROOT}/runtime/hooks/stage-agent-start.mjs"',
            timeout: 10,
          },
        ],
      },
    ],
    SubagentStop: [
      {
        matcher: '^(paqad:)?paqad-',
        hooks: [
          {
            type: 'command',
            command: 'node "${CLAUDE_PLUGIN_ROOT}/runtime/hooks/stage-agent-completion.mjs"',
          },
        ],
      },
      {
        matcher: '.*',
        hooks: [
          {
            type: 'command',
            command: 'node "${CLAUDE_PLUGIN_ROOT}/runtime/hooks/agent-delegation.mjs"',
          },
        ],
      },
    ],
  },
  modules: ['./mod/register.tsx'],
}
