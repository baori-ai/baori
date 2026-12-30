// The files the Codex copy has at its root besides .codex-plugin: the manifest of the Agent Plugins format, its MCP
// file and the marketplace file, in the shape Paqad's published plugin for OpenAI has.
const SCHEMAS = 'https://agent-plugins.org/schemas/1.0.0'

export const CODEX_FILES = {
  manifest: 'plugin.json',
  servers: 'mcp.json',
  marketplace: '.agents/plugins/marketplace.json',
}
export const MANIFEST_SCHEMA = `${SCHEMAS}/plugin.schema.json`
export const SERVERS_SCHEMA = `${SCHEMAS}/mcp.schema.json`

/** The three root files of the Codex copy, by path. */
export function codexRootFiles({ source, version, servers }) {
  const manifest = {
    $schema: MANIFEST_SCHEMA,
    name: source.name,
    version,
    description: source.description,
    homepage: source.homepage,
    extensions: {
      'com.openai': {
        hooks: './hooks/hooks.json',
        interface: {
          displayName: source.displayName ?? source.name,
          shortDescription: source.description,
          websiteURL: source.homepage,
        },
      },
    },
  }
  const stdio = Object.entries(servers).map(([name, one]) => [name, { type: 'stdio', ...one }])
  const entry = {
    name: source.name,
    source: './',
    policy: { installation: 'AVAILABLE', authentication: 'ON_USE' },
    category: 'development',
  }
  return {
    [CODEX_FILES.manifest]: manifest,
    [CODEX_FILES.servers]: { $schema: SERVERS_SCHEMA, mcpServers: Object.fromEntries(stdio) },
    [CODEX_FILES.marketplace]: { name: source.marketplace.key, plugins: [entry] },
  }
}
